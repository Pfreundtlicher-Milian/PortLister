package discovery

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const apiSchema = `{"openapi":"3.1.0","info":{"title":"Messwerte für Geräte","version":"1"},"paths":{}}`

func probeTestServer(t *testing.T, server *httptest.Server, timeout time.Duration) ProbeResult {
	t.Helper()
	host, portText, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	return Probe(context.Background(), host, port, timeout)
}

func TestProbeRecognizesAPIWithDocsDespiteRoot404(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/openapi.json":
			fmt.Fprint(w, apiSchema)
		case "/docs":
			fmt.Fprint(w, `<html><script>SwaggerUIBundle({url:"/openapi.json"})</script></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	result := probeTestServer(t, server, time.Second)
	if !result.API || result.Title != "Messwerte für Geräte" || result.Scheme != "http" ||
		result.DocsPath != "/docs" || result.SchemaPath != "/openapi.json" {
		t.Fatalf("API not recognized: %+v", result)
	}
}

func TestWebUIWithAPISchemaStaysWebUI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<html><head><title>Servicezeiten</title></head><body>UI</body></html>`)
		case "/openapi.json":
			fmt.Fprint(w, apiSchema)
		case "/docs":
			fmt.Fprint(w, `<html><script>SwaggerUIBundle({url:"/openapi.json"})</script></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	result := probeTestServer(t, server, time.Second)
	if result.Kind != "webui" || !result.API || result.Title != "Servicezeiten" ||
		result.DocsPath != "/docs" || result.SchemaPath != "/openapi.json" {
		t.Fatalf("web UI with API misclassified: %+v", result)
	}
}

func TestProbeDoesNotTreatJSONOrSPAFallbackAsOpenAPI(t *testing.T) {
	for _, body := range []string{
		`{"message":"API is running"}`,
		`{"openapi":"1.0","info":{"title":"Wrong version"},"paths":{}}`,
		`{"openapi":"3.1.0","info":{"title":"Missing paths"}}`,
		`<title>Dashboard</title>`,
		apiSchema + strings.Repeat(" ", 1<<20),
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, body)
		}))
		result := probeTestServer(t, server, time.Second)
		server.Close()
		if result.API || result.DocsPath != "" || result.SchemaPath != "" {
			t.Fatalf("invalid API evidence accepted: %+v", result)
		}
	}
}

func TestAPIDocsStayLocalAndSchemaIsFallback(t *testing.T) {
	var externalVisits atomic.Int32
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		externalVisits.Add(1)
	}))
	defer external.Close()
	for _, redoc := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/openapi.json":
				fmt.Fprint(w, apiSchema)
			case "/docs":
				http.Redirect(w, r, external.URL, http.StatusFound)
			case "/redoc":
				if redoc {
					fmt.Fprint(w, `<html><redoc spec-url="/openapi.json"></redoc></html>`)
				} else {
					fmt.Fprint(w, "<html><title>Generic SPA fallback</title></html>")
				}
			default:
				http.NotFound(w, r)
			}
		}))
		result := probeTestServer(t, server, time.Second)
		server.Close()
		expectedPath := ""
		if redoc {
			expectedPath = "/redoc"
		}
		if !result.API || result.DocsPath != expectedPath || result.SchemaPath != "/openapi.json" || externalVisits.Load() != 0 {
			t.Fatalf("unexpected API documentation: %+v externalVisits=%d", result, externalVisits.Load())
		}
	}
}

func TestAPIDocumentationSharesOneTimeoutBudget(t *testing.T) {
	var redocVisits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/openapi.json":
			fmt.Fprint(w, apiSchema)
		case "/docs":
			select {
			case <-r.Context().Done():
			case <-time.After(time.Second):
			}
		case "/redoc":
			redocVisits.Add(1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	start := time.Now()
	result := probeTestServer(t, server, 50*time.Millisecond)
	if !result.API || result.DocsPath != "" || redocVisits.Load() != 0 || time.Since(start) > time.Second {
		t.Fatalf("API detection exceeded its budget: %+v redocVisits=%d", result, redocVisits.Load())
	}
}
func TestAlternativeSchemasAndStandaloneDocumentation(t *testing.T) {
	for _, path := range []string{"/swagger.json", "/v3/api-docs", "/api-docs", "/swagger", "/swagger-ui", "/swagger-ui/index.html", "/api/docs"} {
		t.Run(path, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != path {
					http.NotFound(w, r)
					return
				}
				if strings.HasSuffix(path, ".json") || path == "/v3/api-docs" || path == "/api-docs" {
					fmt.Fprint(w, apiSchema)
				} else {
					fmt.Fprint(w, `<html><title>Meine Schnittstelle</title><script>SwaggerUIBundle({url:"https://example.invalid/schema"})</script></html>`)
				}
			}))
			defer server.Close()
			result := probeTestServer(t, server, time.Second)
			if !result.API || result.Kind != "api" || (result.SchemaPath != path && result.DocsPath != path) {
				t.Fatalf("alternative path not recognized: %+v", result)
			}
			if result.SchemaPath == "" && result.DocsPath == "" {
				t.Fatal("documentation-only API has no link")
			}
			if result.SchemaPath == "" && result.Title != "Meine Schnittstelle" {
				t.Fatalf("documentation title lost: %+v", result)
			}
		})
	}
}

func TestRootHintsAreNotConfirmedAPIs(t *testing.T) {
	for _, test := range []struct {
		name, contentType, body, server, kind, app string
	}{
		{"json", "application/json", `{"message":"ok"}`, "uvicorn", "api-hint", ""},
		{"invalid-json", "application/json", `{"broken"`, "", "http", ""},
		{"generic-server", "text/html", "<html>Tools</html>", "nginx", "webui", ""},
		{"grafana", "text/html", "<html><title>Grafana</title></html>", "nginx", "webui", "Grafana"},
		{"portainer", "text/html", `<html><div id="portainer-app"></div></html>`, "", "webui", "Portainer"},
		{"jellyfin", "text/html", "<html><title>Home - Jellyfin</title></html>", "", "webui", "Jellyfin"},
		{"unrelated-title", "text/html", "<html><title>Grafana alternatives</title></html>", "", "webui", ""},
		{"json-doc-marker", "application/json", `{"error":"SwaggerUIBundle("}`, "", "api-hint", ""},
		{"json-html", "application/json", `{"error":"<script>SwaggerUIBundle({})</script>"}`, "", "api-hint", ""},
		{"quoted-doc-marker", "text/html", "<html><p>SwaggerUIBundle({})</p></html>", "", "webui", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", test.contentType)
				w.Header().Set("Server", test.server)
				fmt.Fprint(w, test.body)
			}))
			defer server.Close()
			result := probeTestServer(t, server, time.Second)
			if result.API || result.Kind != test.kind || result.Application != test.app || result.Evidence == "" {
				t.Fatalf("incorrect root inference: %+v", result)
			}
		})
	}
}

func TestGraphQLUsesOnlyUnparameterizedGETAndRemainsAHint(t *testing.T) {
	var visits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RawQuery != "" {
			t.Errorf("unexpected probe: %s %s", r.Method, r.URL)
		}
		if r.URL.Path == "/graphql" {
			visits.Add(1)
			fmt.Fprint(w, `<html><script>GraphQLPlayground.init({})</script></html>`)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	result := probeTestServer(t, server, time.Second)
	if result.API || result.Kind != "api-hint" || result.DocsPath != "/graphql" || visits.Load() != 1 {
		t.Fatalf("GraphQL incorrectly classified: %+v", result)
	}
}
