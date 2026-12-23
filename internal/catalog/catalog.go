package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Pfreundtlicher-Milian/PortLister/internal/config"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/discovery"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/model"
)

type Snapshot struct {
	Services      []model.Service `json:"services"`
	UpdatedAt     time.Time       `json:"updated_at"`
	Ready         bool            `json:"ready"`
	Errors        []string        `json:"errors"`
	PublicBaseURL string          `json:"public_base_url"`
}

type Collect func(context.Context) []model.Result
type Probe func(context.Context, string, int, time.Duration) discovery.ProbeResult

type Catalog struct {
	config  config.Config
	collect Collect
	probe   Probe
	mu      sync.RWMutex
	refresh sync.Mutex
	current Snapshot
	sources map[string][]model.Service
}

func New(c config.Config, collect Collect, probe Probe) *Catalog {
	return &Catalog{
		config: c, collect: collect, probe: probe, sources: make(map[string][]model.Service),
		current: Snapshot{Services: []model.Service{}, Errors: []string{}, PublicBaseURL: c.PublicBaseURL},
	}
}

func (c *Catalog) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s := c.current
	s.Services = append([]model.Service{}, s.Services...)
	s.Errors = append([]string{}, s.Errors...)
	return s
}

func (c *Catalog) Run(ctx context.Context) {
	c.Refresh(ctx)
	ticker := time.NewTicker(c.config.RefreshInterval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.Refresh(ctx)
		}
	}
}

func (c *Catalog) Refresh(ctx context.Context) {
	c.refresh.Lock()
	defer c.refresh.Unlock()
	now := time.Now().UTC()
	errs := []string{}
	for _, result := range c.collect(ctx) {
		if result.Err != nil {
			message := fmt.Sprintf("%s: %v", result.Source, result.Err)
			errs = append(errs, message)
			slog.Warn("Diensterkennung fehlgeschlagen", "source", result.Source, "error", result.Err)
			for i := range c.sources[result.Source] {
				c.sources[result.Source][i].Stale = true
			}
			continue
		}
		for i := range result.Services {
			result.Services[i].ObservedAt = now
		}
		c.sources[result.Source] = result.Services
	}
	merged := make(map[string]model.Service)
	// Linux first, so Docker metadata can supply a more useful name.
	for _, source := range []string{"linux", "docker"} {
		for _, service := range c.sources[source] {
			if c.config.Excluded(service.Port) || c.hidden(service) {
				continue
			}
			if old, ok := merged[service.Key()]; ok {
				service.Source = old.Source + ", " + service.Source
				service.Stale = old.Stale || service.Stale
				if service.Name == "" {
					service.Name = old.Name
				}
				if old.ObservedAt.Before(service.ObservedAt) {
					service.ObservedAt = old.ObservedAt
				}
			}
			merged[service.Key()] = service
		}
	}
	services := make([]model.Service, 0, len(merged))
	for _, service := range merged {
		services = append(services, service)
	}
	previous := make(map[string]model.Service)
	for _, service := range c.Snapshot().Services {
		previous[service.Key()] = service
	}
	jobs := make(chan int)
	var workers sync.WaitGroup
	for range c.config.ProbeConcurrency {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				s := &services[i]
				result := c.probe(ctx, s.Address, s.Port, time.Duration(c.config.ProbeTimeoutMS)*time.Millisecond)
				if s.Stale && result.Scheme == "" {
					old := previous[s.Key()]
					result.Scheme, result.Title = old.Scheme, old.Title
					result.API, result.DocsPath, result.SchemaPath = old.API, old.DocsPath, old.SchemaPath
					result.Kind, result.Application, result.Evidence = old.Kind, old.Application, old.Evidence
				}
				s.Scheme, s.Title = result.Scheme, result.Title
				s.API, s.DocsPath, s.SchemaPath = result.API, result.DocsPath, result.SchemaPath
				s.Kind, s.Application, s.Evidence = result.Kind, result.Application, result.Evidence
				s.Category = "Unbekannt"
				if s.Name != "" {
					s.Category = "Weitere TCP-Dienste"
				}
				if hint := protocolHint(s.Port); hint != "" {
					s.Protocol = hint + " (Portvermutung)"
					s.Category = "Weitere TCP-Dienste"
				}
				if s.Name == "" {
					s.Name = result.Title
				}
				if s.Name == "" {
					s.Name = s.DockerHint
				}
				if s.Name == "" && s.Application != "" {
					s.Name = s.Application + " (vermutet)"
				}
				if s.Name == "" && s.Image != "" {
					s.Name = s.Image + " (Image-Hinweis)"
				}
				if s.Name == "" {
					s.Name = "Unbekannter Dienst"
				}
				if result.Scheme != "" {
					s.Category = "Weboberflächen"
					s.Protocol = strings.ToUpper(result.Scheme)
					if result.Kind == "http" {
						s.Category = "HTTP-Dienste"
					}
					if result.Kind == "api-hint" {
						s.Category = "API-Hinweise"
					}
				}
				if result.API {
					s.Protocol = strings.ToUpper(result.Scheme) + " / API"
					if result.SchemaPath != "" {
						s.Protocol = strings.ToUpper(result.Scheme) + " / OpenAPI"
					}
					if result.Kind != "webui" {
						s.Category = "APIs"
					}
				}
				for _, override := range c.config.Overrides {
					if !matches(override, *s) {
						continue
					}
					if override.Name != "" {
						s.Name = override.Name
					}
					if override.URL != "" {
						s.URL = override.URL
						if !s.API {
							s.Category = "Weboberflächen"
						}
					}
					if override.Category != "" {
						s.Category = override.Category
					}
				}
			}
		}()
	}
	for i := range services {
		jobs <- i
	}
	close(jobs)
	workers.Wait()
	if ctx.Err() != nil {
		return
	}
	sort.Slice(services, func(i, j int) bool {
		if services[i].Port != services[j].Port {
			return services[i].Port < services[j].Port
		}
		return services[i].Address < services[j].Address
	})
	c.mu.Lock()
	c.current = Snapshot{
		Services: services, Errors: errs, UpdatedAt: now, Ready: true,
		PublicBaseURL: c.config.PublicBaseURL,
	}
	c.mu.Unlock()
}

func matches(o config.Override, s model.Service) bool {
	return o.Port == s.Port && (o.Address == "" || net.ParseIP(o.Address).Equal(net.ParseIP(s.Address)))
}

func (c *Catalog) hidden(s model.Service) bool {
	for _, o := range c.config.Overrides {
		if matches(o, s) && o.Hidden {
			return true
		}
	}
	return false
}

func protocolHint(port int) string {
	switch port {
	case 22:
		return "SSH"
	case 25, 465, 587:
		return "SMTP"
	case 53:
		return "DNS/TCP"
	case 143, 993:
		return "IMAP"
	case 389, 636:
		return "LDAP"
	case 445:
		return "SMB"
	case 3306:
		return "MySQL"
	case 5432:
		return "PostgreSQL"
	case 6379:
		return "Redis"
	}
	return ""
}
