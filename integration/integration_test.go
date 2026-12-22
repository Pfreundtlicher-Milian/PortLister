//go:build integration && linux

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Pfreundtlicher-Milian/PortLister/internal/catalog"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/discovery"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/model"
)

func TestLinuxDockerAndAutomaticLifecycle(t *testing.T) {
	base := required(t, "PORTLISTER_TEST_URL")
	proxyURL := required(t, "PORTLISTER_TEST_DOCKER_URL")
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}

	for _, path := range []string{"/version", "/containers/json?all=1", "/containers/id/archive?path=/"} {
		response, err := client.Get(proxyURL + path)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 403 {
			t.Fatalf("Docker endpoint allowed: %s: %d", path, response.StatusCode)
		}
	}
	for _, method := range []string{"POST", "DELETE", "HEAD"} {
		request, _ := http.NewRequest(method, proxyURL+"/containers/json", nil)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 405 {
			t.Fatalf("Docker method allowed: %s: %d", method, response.StatusCode)
		}
	}
	dockerResult := discovery.Docker(context.Background(), proxyURL)
	if dockerResult.Err != nil {
		t.Fatal(dockerResult.Err)
	}
	var dockerService model.Service
	for _, service := range dockerResult.Services {
		if service.Name == "portlister-integration-web" {
			dockerService = service
			break
		}
	}
	if dockerService.Port == 0 {
		t.Fatalf("published Docker fixture missing: %+v", dockerResult)
	}

	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	web := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<title>PortLister Lifecycle Fixture</title>")
	}))
	web.Listener.Close()
	web.Listener = listener
	web.Start()
	defer web.Close()
	localOnly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer localOnly.Close()
	_, localPortText, _ := net.SplitHostPort(localOnly.Listener.Addr().String())
	localPort, _ := strconv.Atoi(localPortText)

	linux := discovery.Linux("/proc/net")
	if linux.Err != nil {
		t.Fatal(linux.Err)
	}
	found := false
	for _, service := range linux.Services {
		if service.Port == port {
			found = true
		}
		if service.Port == localPort {
			t.Fatal("loopback-only listener included")
		}
	}
	if !found {
		t.Fatal("real Linux listener not detected")
	}
	snapshot := await(t, client, base, func(snapshot catalog.Snapshot) bool {
		var native, docker bool
		for _, service := range snapshot.Services {
			if service.Port == port && service.Title == "PortLister Lifecycle Fixture" && service.Category == "Weboberflaechen" {
				native = true
			}
			if service.Port == dockerService.Port && strings.Contains(service.Source, "docker") && service.Scheme == "http" {
				docker = true
			}
		}
		return native && docker
	})
	for _, service := range snapshot.Services {
		if service.Port == localPort || service.Port == 8080 || service.Port == 23750 {
			t.Fatalf("hidden infrastructure/local endpoint included: %+v", service)
		}
	}
	web.Close()
	await(t, client, base, func(snapshot catalog.Snapshot) bool {
		for _, service := range snapshot.Services {
			if service.Port == port {
				return false
			}
		}
		return true
	})
}

func required(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("%s is required for Linux integration tests", name)
	}
	return value
}

func await(t *testing.T, client *http.Client, base string, match func(catalog.Snapshot) bool) catalog.Snapshot {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	var snapshot catalog.Snapshot
	for time.Now().Before(deadline) {
		response, err := client.Get(base + "/api/services")
		if err != nil {
			t.Fatal(err)
		}
		err = json.NewDecoder(response.Body).Decode(&snapshot)
		response.Body.Close()
		if response.StatusCode != 200 || err != nil {
			t.Fatalf("snapshot: HTTP %d: %v", response.StatusCode, err)
		}
		if snapshot.Ready && len(snapshot.Errors) == 0 && match(snapshot) {
			return snapshot
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("automatic catalog update did not converge: %+v", snapshot)
	return snapshot
}
