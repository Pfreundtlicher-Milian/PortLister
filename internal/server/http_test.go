package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Pfreundtlicher-Milian/PortLister/internal/catalog"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/config"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/discovery"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/model"
)

func TestDashboardAndAPIWithoutLogin(t *testing.T) {
	c := config.Config{Listen: "0.0.0.0:8080", ProbeConcurrency: 1}
	cat := catalog.New(c, func(context.Context) []model.Result {
		return []model.Result{{Source: "linux", Services: []model.Service{{Address: "0.0.0.0", Port: 3000, Source: "linux"}}}}
	}, func(context.Context, string, int, time.Duration) discovery.ProbeResult {
		return discovery.ProbeResult{Scheme: "http", Title: "Mein Tool"}
	})
	cat.Refresh(context.Background())
	handler := New(cat)
	for _, path := range []string{"/", "/app.js", "/links.mjs", "/style.css", "/icon.svg", "/api/services"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "http://server"+path, nil))
		if w.Code != 200 || len(w.Result().Cookies()) != 0 {
			t.Fatalf("%s: status=%d cookies=%v", path, w.Code, w.Result().Cookies())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("catalog or UI might be cached: %s", path)
		}
		if path == "/api/services" {
			var snapshot catalog.Snapshot
			if err := json.Unmarshal(w.Body.Bytes(), &snapshot); err != nil {
				t.Fatal(err)
			}
			if len(snapshot.Services) != 1 || snapshot.Services[0].Name != "Mein Tool" {
				t.Fatalf("unexpected API: %+v", snapshot)
			}
		}
		if path == "/" && !strings.Contains(w.Body.String(), "keine Anmeldung") {
			t.Fatal("missing LAN-only notice")
		}
		if strings.HasSuffix(path, ".mjs") && !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
			t.Fatal("module has invalid content type")
		}
	}
	for _, path := range []string{"/login", "/config.json", "/unknown"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "http://server"+path, nil))
		if w.Code != 404 {
			t.Fatalf("%s: expected 404, got %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("POST", "http://server/api/services", nil))
	if w.Code != 405 {
		t.Fatal("catalog API accepted a write")
	}
}
