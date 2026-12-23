package catalog

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pfreundtlicher-Milian/PortLister/internal/config"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/discovery"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/model"
)

func TestCatalogLifecycleAndPartialFailure(t *testing.T) {
	c := config.Config{Listen: "0.0.0.0:8080", ProbeConcurrency: 2, ProbeTimeoutMS: 100}
	results := []model.Result{
		{Source: "linux", Services: []model.Service{{Address: "0.0.0.0", Port: 3000, Source: "linux"}}},
		{Source: "docker", Services: []model.Service{
			{Address: "0.0.0.0", Port: 3000, Name: "grafana", Source: "docker"},
			{Address: "::", Port: 3000, Name: "grafana", Source: "docker"},
		}},
	}
	probeWorks := true
	cat := New(c, func(context.Context) []model.Result { return results }, func(context.Context, string, int, time.Duration) discovery.ProbeResult {
		if !probeWorks {
			return discovery.ProbeResult{}
		}
		return discovery.ProbeResult{Scheme: "http", Title: "Dashboard"}
	})
	cat.Refresh(context.Background())
	snapshot := cat.Snapshot()
	if len(snapshot.Services) != 2 || snapshot.Services[0].Name != "grafana" || snapshot.Services[0].Source != "linux, docker" {
		t.Fatalf("unexpected initial catalog: %+v", snapshot)
	}
	results = []model.Result{{Source: "linux"}, {Source: "docker", Err: errors.New("unavailable")}}
	probeWorks = false
	cat.Refresh(context.Background())
	snapshot = cat.Snapshot()
	if len(snapshot.Errors) != 1 || len(snapshot.Services) != 2 || !snapshot.Services[0].Stale || snapshot.Services[0].Scheme != "http" {
		t.Fatalf("partial failure lost stale metadata: %+v", snapshot)
	}
	results = []model.Result{{Source: "linux"}, {Source: "docker"}}
	cat.Refresh(context.Background())
	snapshot = cat.Snapshot()
	if len(snapshot.Errors) != 0 || len(snapshot.Services) != 0 {
		t.Fatalf("removed services remain: %+v", snapshot)
	}
	results = []model.Result{{Source: "linux", Services: []model.Service{{Address: "0.0.0.0", Port: 22, Source: "linux"}}}}
	cat.Refresh(context.Background())
	if s := cat.Snapshot().Services[0]; s.Category != "Weitere TCP-Dienste" || s.Protocol != "SSH (Portvermutung)" {
		t.Fatalf("new TCP service not classified: %+v", s)
	}
}

func TestOverridesAndInfrastructureExclusion(t *testing.T) {
	c := config.Config{
		Listen: "0.0.0.0:08080", DockerURL: "http://127.0.0.1:023750", ProbeConcurrency: 1,
		Overrides: []config.Override{
			{Port: 3000, Name: "Monitoring", URL: "https://monitor.lan/app", Category: "Meine Tools"},
			{Port: 4000, Hidden: true},
		},
	}

	var services []model.Service
	for _, port := range []int{3000, 4000, 8080, 23750} {
		services = append(services, model.Service{Address: "0.0.0.0", Port: port, Source: "linux"})
	}
	cat := New(c, func(context.Context) []model.Result {
		return []model.Result{{Source: "linux", Services: services}}
	}, func(_ context.Context, _ string, port int, _ time.Duration) discovery.ProbeResult {
		if port != 3000 {
			t.Errorf("hidden/infrastructure endpoint probed: %d", port)
		}
		return discovery.ProbeResult{}
	})
	cat.Refresh(context.Background())
	snapshot := cat.Snapshot()
	if len(snapshot.Services) != 1 {
		t.Fatalf("unexpected services: %+v", snapshot)
	}
	s := snapshot.Services[0]
	if s.Name != "Monitoring" || s.URL != "https://monitor.lan/app" || s.Category != "Meine Tools" {
		t.Fatalf("override not applied: %+v", s)
	}
}

func TestRunRefreshesWithoutManualTrigger(t *testing.T) {
	var available atomic.Bool
	available.Store(true)
	c := config.Config{Listen: "0.0.0.0:8080", RefreshSeconds: 5, ProbeConcurrency: 1}
	cat := New(c, func(context.Context) []model.Result {
		result := model.Result{Source: "linux"}
		if available.Load() {
			result.Services = []model.Service{{Address: "0.0.0.0", Port: 3000, Source: "linux"}}
		}
		return []model.Result{result}
	}, func(context.Context, string, int, time.Duration) discovery.ProbeResult {
		return discovery.ProbeResult{Scheme: "http"}
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		cat.Run(ctx)
	}()
	defer func() { cancel(); <-done }()
	wait := func(count int) {
		t.Helper()
		deadline := time.Now().Add(7 * time.Second)
		for time.Now().Before(deadline) {
			snapshot := cat.Snapshot()
			if snapshot.Ready && len(snapshot.Services) == count {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("automatic refresh did not produce %d services", count)
	}
	wait(1)
	available.Store(false)
	wait(0)
}

func TestAPIClassificationOverridesAndStaleDocumentation(t *testing.T) {
	c := config.Config{
		Listen: "0.0.0.0:8080", ProbeConcurrency: 1,
		Overrides: []config.Override{{Port: 1900, Name: "Gerätedaten", URL: "https://api.example/docs"}},
	}

	failed := false
	cat := New(c, func(context.Context) []model.Result {
		if failed {
			return []model.Result{{Source: "linux", Err: errors.New("unavailable")}}
		}
		return []model.Result{{Source: "linux", Services: []model.Service{{Address: "0.0.0.0", Port: 1900, Source: "linux"}}}}
	}, func(context.Context, string, int, time.Duration) discovery.ProbeResult {
		if failed {
			return discovery.ProbeResult{}
		}
		return discovery.ProbeResult{Scheme: "http", Title: "API", API: true, DocsPath: "/docs", SchemaPath: "/openapi.json"}
	})
	cat.Refresh(context.Background())
	service := cat.Snapshot().Services[0]
	if !service.API || service.Category != "APIs" || service.DocsPath != "/docs" || service.Name != "Gerätedaten" ||
		service.URL != "https://api.example/docs" || service.SchemaPath != "/openapi.json" {
		t.Fatalf("API metadata/overrides lost: %+v", service)
	}
	failed = true
	cat.Refresh(context.Background())
	service = cat.Snapshot().Services[0]
	if !service.Stale || !service.API || service.Category != "APIs" || service.DocsPath != "/docs" {
		t.Fatalf("stale API metadata lost: %+v", service)
	}
}

func TestHintsPreserveDockerNamesAndDoNotConfirmAPIs(t *testing.T) {
	c := config.Config{Listen: "0.0.0.0:8080", ProbeConcurrency: 1}
	failed := false
	cat := New(c, func(context.Context) []model.Result {
		if failed {
			return []model.Result{{Source: "docker", Err: errors.New("unavailable")}}
		}
		return []model.Result{{Source: "docker", Services: []model.Service{
			{Address: "0.0.0.0", Port: 3000, Name: "mein-container", Source: "docker", Image: "grafana/grafana", DockerHint: "Monitoring"},
			{Address: "0.0.0.0", Port: 3001, Source: "docker", Image: "grafana/grafana", DockerHint: "Metrics"},
		}}}
	}, func(_ context.Context, _ string, port int, _ time.Duration) discovery.ProbeResult {
		if failed || port == 3001 {
			return discovery.ProbeResult{}
		}
		return discovery.ProbeResult{Scheme: "http", Kind: "api-hint", Evidence: "JSON-Antwort", Application: "Grafana"}
	})
	cat.Refresh(context.Background())
	services := cat.Snapshot().Services
	if services[0].Name != "mein-container" || services[0].API || services[0].Category != "API-Hinweise" ||
		services[1].Name != "Metrics" || services[1].API || services[1].Application != "" || services[1].Scheme != "" {
		t.Fatalf("hints incorrectly promoted: %+v", services)
	}
	failed = true
	cat.Refresh(context.Background())
	service := cat.Snapshot().Services[0]
	if !service.Stale || service.Kind != "api-hint" || service.Evidence != "JSON-Antwort" ||
		service.Image != "grafana/grafana" || service.Application != "Grafana" {
		t.Fatalf("stale hints lost: %+v", service)
	}
}
