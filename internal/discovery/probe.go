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
	Scheme     string
	Title      string
	API        bool
	DocsPath   string
	SchemaPath string
}

type probePage struct {
	StatusCode int
	Body       []byte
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
	return probePage{StatusCode: resp.StatusCode, Body: body}, err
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
	page, err := fetchPage(ctx, client, base+"/openapi.json", 1<<20)
	if err != nil || page.StatusCode != http.StatusOK {
		return
	}
	var schema struct {
		OpenAPI string                     `json:"openapi"`
		Swagger string                     `json:"swagger"`
		Paths   map[string]json.RawMessage `json:"paths"`
		Info    struct {
			Title string `json:"title"`
		} `json:"info"`
	}
	if err := json.Unmarshal(page.Body, &schema); err != nil || schema.Paths == nil ||
		(!strings.HasPrefix(schema.OpenAPI, "3.") && schema.Swagger != "2.0") || cleanTitle(schema.Info.Title) == "" {
		return
	}
	result.API, result.SchemaPath, result.Title = true, "/openapi.json", cleanTitle(schema.Info.Title)
	for _, path := range []string{"/docs", "/redoc"} {
		page, err := fetchPage(ctx, client, base+path, 64<<10)
		if err != nil || page.StatusCode != http.StatusOK {
			continue
		}
		body := strings.ToLower(string(page.Body))
		if strings.Contains(body, "swaggeruibundle") || strings.Contains(body, "<redoc") || strings.Contains(body, "redoc.init(") {
			result.DocsPath = path
			return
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
