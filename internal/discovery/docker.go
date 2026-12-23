package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Pfreundtlicher-Milian/PortLister/internal/model"
)

type container struct {
	Names  []string          `json:"Names"`
	Image  string            `json:"Image"`
	Labels map[string]string `json:"Labels"`
	Ports  []struct {
		IP         string `json:"IP"`
		PublicPort int    `json:"PublicPort"`
		Type       string `json:"Type"`
	} `json:"Ports"`
}

func Docker(ctx context.Context, baseURL string) model.Result {
	result := model.Result{Source: "docker"}
	client := &http.Client{
		Timeout:       5 * time.Second,
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/containers/json", nil)
	if err != nil {
		result.Err = err
		return result
	}
	resp, err := client.Do(req)
	if err != nil {
		result.Err = fmt.Errorf("Docker-Proxy nicht erreichbar: %w", err)
		return result
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		result.Err = fmt.Errorf("Docker-Proxy antwortet mit HTTP %d", resp.StatusCode)
		return result
	}
	limited := &io.LimitedReader{R: resp.Body, N: (4 << 20) + 1}
	var containers []container
	decoder := json.NewDecoder(limited)
	if err := decoder.Decode(&containers); err != nil {
		result.Err = fmt.Errorf("Docker-Antwort: %w", err)
		return result
	}
	if err := decoder.Decode(new(any)); err != io.EOF || limited.N <= 0 || containers == nil {
		result.Err = fmt.Errorf("Docker-Antwort zu groß oder ungültig")
		return result
	}
	for _, c := range containers {
		name := ""
		if len(c.Names) > 0 {
			name = cleanTitle(strings.TrimPrefix(c.Names[0], "/"))
		}
		hint := cleanTitle(c.Labels["org.opencontainers.image.title"])
		if hint == "" {
			hint = cleanTitle(c.Labels["com.docker.compose.service"])
		}
		for _, p := range c.Ports {
			if p.Type != "tcp" || p.PublicPort < 1 || p.PublicPort > 65535 {
				continue
			}
			ip := net.ParseIP(p.IP)
			if p.IP == "" {
				ip = net.IPv4zero
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
				continue
			}
			result.Services = append(result.Services, model.Service{
				Address: ip.String(), Port: p.PublicPort, Name: name, Source: "docker",
				Image: cleanTitle(c.Image), DockerHint: hint,
			})
		}
	}
	return result
}
