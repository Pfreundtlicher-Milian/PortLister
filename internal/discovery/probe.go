package discovery

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"
)

type ProbeResult struct {
	Scheme      string
	Title       string
	API         bool
	DocsPath    string
	SchemaPath  string
	Kind        string
	Application string
	Evidence    string
}

type probePage struct {
	StatusCode  int
	Body        []byte
	ContentType string
	Server      string
}

func fetchPage(ctx context.Context, client *http.Client, target string, limit int64) (probePage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return probePage{}, err
	}
	req.Header.Set("User-Agent", "PortLister/1 local-service-discovery")
	resp, err := client.Do(req)
	if err != nil {
		return probePage{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(body)) > limit {
		body = body[:limit]
		err = errors.New("Antwort überschreitet das Größenlimit")
	}
	return probePage{
		StatusCode: resp.StatusCode, Body: body,
		ContentType: resp.Header.Get("Content-Type"), Server: resp.Header.Get("Server"),
	}, err
}

func Probe(ctx context.Context, address string, port int, timeout time.Duration) ProbeResult {
	ip := net.ParseIP(address)
	if ip == nil {
		return ProbeResult{}
	}
	if ip.IsUnspecified() {
		address = "127.0.0.1"
		if ip.To4() == nil {
			address = "::1"
		}
	} else if !localIP(ip) {
		return ProbeResult{}
	}
	transport := &http.Transport{
		Proxy: nil, DisableKeepAlives: true,
		// Local protocol detection only; this does not assert certificate trust.
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport, Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	// HTTPS first also handles TLS listeners that return an HTTP error to plaintext.
	for _, scheme := range []string{"https", "http"} {
		base := scheme + "://" + net.JoinHostPort(address, strconv.Itoa(port))
		page, err := fetchPage(ctx, client, base+"/", 64<<10)
		if err != nil && page.StatusCode == 0 {
			continue
		}
		// Response headers still identify HTTP when its body is incomplete or truncated.
		result := ProbeResult{Scheme: scheme, Title: ReadTitle(strings.NewReader(string(page.Body)))}
		classifyPage(page, &result)
		if (page.StatusCode >= 200 && page.StatusCode < 300) || page.StatusCode == http.StatusNotFound {
			apiCtx, cancel := context.WithTimeout(ctx, timeout)
			detectAPI(apiCtx, client, base, &result)
			cancel()
		}
		return result
	}
	return ProbeResult{}
}

func detectAPI(ctx context.Context, client *http.Client, base string, result *ProbeResult) {
	// A real HTML root stays a web UI; a found schema only adds the API flag.
	webUI := result.Kind == "webui"
	for _, path := range []string{"/openapi.json", "/swagger.json", "/v3/api-docs", "/api-docs"} {
		if ctx.Err() != nil {
			return
		}
		page, err := fetchPage(ctx, client, base+path, 1<<20)
		if err != nil || page.StatusCode != http.StatusOK {
			continue
		}
		if title := schemaTitle(page.Body); title != "" {
			result.API = true
			result.SchemaPath = path
			if webUI {
				result.Evidence += "; OpenAPI-Schema: " + path
			} else {
				result.Kind, result.Title = "api", title
				result.Evidence = "OpenAPI-Schema: " + path
			}
			break
		}
	}
	for _, path := range []string{"/docs", "/redoc", "/swagger", "/swagger-ui", "/swagger-ui/index.html", "/api/docs", "/graphql"} {
		if ctx.Err() != nil {
			return
		}
		page, err := fetchPage(ctx, client, base+path, 64<<10)
		if err != nil || page.StatusCode != http.StatusOK {
			continue
		}
		marker := documentationKind(page.Body)
		if marker == "" {
			continue
		}
		if marker == "GraphQL-Oberfläche" && !result.API && !webUI {
			result.Kind = "api-hint"
			result.DocsPath = path
			result.Evidence = marker + ": " + path + " (Hinweis)"
		} else if marker != "GraphQL-Oberfläche" {
			result.API, result.DocsPath = true, path
			if !webUI {
				result.Kind = "api"
			}
			if webUI {
				result.Evidence += "; " + marker + ": " + path
			} else if result.SchemaPath == "" {
				result.Evidence = marker + ": " + path
				if title := ReadTitle(strings.NewReader(string(page.Body))); title != "" {
					result.Title = title
				}
			}
		} else {
			continue
		}
		return
	}
}

func schemaTitle(body []byte) string {
	var schema struct {
		OpenAPI string                     `json:"openapi"`
		Swagger string                     `json:"swagger"`
		Paths   map[string]json.RawMessage `json:"paths"`
		Info    struct {
			Title string `json:"title"`
		} `json:"info"`
	}
	if err := json.Unmarshal(body, &schema); err != nil || schema.Paths == nil ||
		(!strings.HasPrefix(schema.OpenAPI, "3.") && schema.Swagger != "2.0") || cleanTitle(schema.Info.Title) == "" {
		return ""
	}
	return cleanTitle(schema.Info.Title)
}

func documentationKind(body []byte) string {
	if json.Valid(body) {
		return ""
	}
	tokenizer := html.NewTokenizer(strings.NewReader(string(body)))
	inScript := false
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken:
			tag, _ := tokenizer.TagName()
			if strings.EqualFold(string(tag), "redoc") {
				return "ReDoc"
			}
			inScript = strings.EqualFold(string(tag), "script")
		case html.EndTagToken:
			inScript = false
		case html.TextToken:
			if !inScript {
				continue
			}
			script := strings.ToLower(strings.Join(strings.Fields(string(tokenizer.Text())), ""))
			if strings.Contains(script, "swaggeruibundle(") {
				return "Swagger UI"
			}
			if strings.Contains(script, "redoc.init(") {
				return "ReDoc"
			}
			if strings.Contains(script, "graphiql.createfetcher(") || strings.Contains(script, "graphqlplayground.init(") {
				return "GraphQL-Oberfläche"
			}
		}
	}
}

func classifyPage(page probePage, result *ProbeResult) {
	body := strings.ToLower(string(page.Body))
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(page.ContentType, ";")[0]))
	result.Kind, result.Evidence = "http", "HTTP-Antwort"
	if (contentType == "application/json" || strings.HasSuffix(contentType, "+json")) && json.Valid(page.Body) {
		result.Kind, result.Evidence = "api-hint", "JSON-Antwort (API-Hinweis, kein Schema bestätigt)"
	} else if page.StatusCode != http.StatusNotFound &&
		(contentType == "text/html" || strings.Contains(body, "<html") || result.Title != "") {
		result.Kind, result.Evidence = "webui", "HTML-Oberfläche"
	}
	title := strings.ToLower(result.Title)
	for _, app := range []struct {
		name, title, marker string
	}{
		{"Grafana", "grafana", "grafanabootdata"},
		{"Portainer", "portainer", "portainer-app"},
		{"Jellyfin", "jellyfin", "jellyfin-apiclient"},
	} {
		if title == app.title || strings.HasPrefix(title, app.title+" |") ||
			strings.HasSuffix(title, " - "+app.title) || strings.Contains(body, app.marker) {
			result.Application = app.name
			result.Evidence += "; " + app.name + " anhand Titel/Inhalt vermutet"
			break
		}
	}
	if marker := documentationKind(page.Body); marker != "" && page.StatusCode >= 200 && page.StatusCode < 300 {
		result.DocsPath = "/"
		result.Evidence = marker + ": /"
		if marker == "GraphQL-Oberfläche" {
			result.Kind = "api-hint"
		} else {
			result.API, result.Kind = true, "api"
		}
	}
	for _, server := range []string{"nginx", "apache", "uvicorn", "gunicorn"} {
		if strings.HasPrefix(strings.ToLower(page.Server), server) {
			result.Evidence += "; Server-Header: " + server + " (kein Anwendungsnachweis)"
			break
		}
	}
}

func localIP(ip net.IP) bool {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		slog.Warn("Lokale Netzwerkadressen konnten nicht gelesen werden; Protokollprüfung ausgelassen", "error", err)
		return false
	}
	for _, address := range addresses {
		if ipNet, ok := address.(*net.IPNet); ok && ipNet.IP.Equal(ip) {
			return true
		}
	}
	return false
}

func ReadTitle(r io.Reader) string {
	tokenizer := html.NewTokenizer(r)
	inTitle := false
	var text strings.Builder
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken:
			name, _ := tokenizer.TagName()
			if strings.EqualFold(string(name), "title") {
				inTitle = true
			}
		case html.TextToken:
			if inTitle {
				text.Write(tokenizer.Text())
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			if inTitle && strings.EqualFold(string(name), "title") {
				return cleanTitle(text.String())
			}
		}
	}
}

func cleanTitle(value string) string {
	value = strings.Join(strings.FieldsFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " ")
	runes := []rune(value)
	if len(runes) > 160 {
		value = string(runes[:160])
	}
	return value
}
