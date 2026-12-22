package discovery

import (
	"context"
	"crypto/tls"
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
	Scheme string
	Title  string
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
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+"://"+net.JoinHostPort(address, strconv.Itoa(port))+"/", nil)
		if err != nil {
			return ProbeResult{}
		}
		req.Header.Set("User-Agent", "PortLister/1 local-service-discovery")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		title := ReadTitle(io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		return ProbeResult{Scheme: scheme, Title: title}
	}
	return ProbeResult{}
}

func localIP(ip net.IP) bool {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		slog.Warn("Lokale Netzwerkadressen konnten nicht gelesen werden; Protokollpruefung ausgelassen", "error", err)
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
				value := strings.Join(strings.FieldsFunc(text.String(), func(r rune) bool {
					return unicode.IsSpace(r) || unicode.IsControl(r)
				}), " ")
				runes := []rune(value)
				if len(runes) > 160 {
					value = string(runes[:160])
				}
				return value
			}
		}
	}
}
