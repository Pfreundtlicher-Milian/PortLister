package dockerproxy

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"
)

func New(socket string) http.Handler {
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "unix", socket)
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return handler(client)
}

func handler(client *http.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.EscapedPath() != "/containers/json" || r.URL.RawQuery != "" || r.URL.ForceQuery {
			http.Error(w, "Docker-Endpunkt nicht freigegeben", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "Nur GET erlaubt", http.StatusMethodNotAllowed)
			return
		}
		// Construct a new request: no caller paths, query parameters, bodies or headers reach Docker.
		request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "http://docker/containers/json?all=0", nil)
		if err != nil {
			slog.Error("Docker-Proxy-Anfrage", "error", err)
			http.Error(w, "Docker-Anfrage fehlgeschlagen", http.StatusBadGateway)
			return
		}
		response, err := client.Do(request)
		if err != nil {
			slog.Error("Docker-Socket nicht erreichbar", "error", err)
			http.Error(w, "Docker nicht erreichbar", http.StatusBadGateway)
			return
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			slog.Error("Docker-API-Fehler", "status", response.StatusCode)
			http.Error(w, fmt.Sprintf("Docker-API meldet HTTP %d", response.StatusCode), http.StatusBadGateway)
			return
		}
		body, err := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
		if err != nil || len(body) > 4<<20 {
			slog.Error("Docker-Antwort unlesbar oder zu gross", "error", err)
			http.Error(w, "Docker-Antwort unlesbar oder zu gross", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(body); err != nil {
			slog.Warn("Docker-Proxy-Antwort abgebrochen", "error", err)
		}
	})
}
