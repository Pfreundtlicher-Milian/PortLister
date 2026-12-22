package server

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/Pfreundtlicher-Milian/PortLister/internal/catalog"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/web"
)

func New(cat *catalog.Catalog) http.Handler {
	mux := http.NewServeMux()
	files, err := fs.Sub(web.Files, "static")
	if err != nil {
		panic(err)
	}
	assets := http.FileServer(http.FS(files))
	mux.HandleFunc("GET /api/services", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err := json.NewEncoder(w).Encode(cat.Snapshot()); err != nil {
			slog.Error("Katalogantwort fehlgeschlagen", "error", err)
		}
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/app.js" && r.URL.Path != "/style.css" && r.URL.Path != "/links.mjs" && r.URL.Path != "/icon.svg" {
			http.NotFound(w, r)
			return
		}
		assets.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; object-src 'none'")
		mux.ServeHTTP(w, r)
	})
}
