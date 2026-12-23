package discovery

import (
	"context"
	"encoding/binary"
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

func TestParseTCP(t *testing.T) {
	input := `header
0: 00000000:1F90 00000000:0000 0A
1: 0100007F:1F91 00000000:0000 0A
2: 0101A8C0:0016 00000000:0000 01
3: 0101A8C0:0016 00000000:0000 0A
`
	services, err := ParseTCP(strings.NewReader(input), false, binary.LittleEndian)
	if err != nil || len(services) != 2 {
		t.Fatalf("services=%+v err=%v", services, err)
	}
	if services[0].Address != "0.0.0.0" || services[0].Port != 8080 || services[1].Address != "192.168.1.1" {
		t.Fatalf("unexpected services: %+v", services)
	}
	ipv6 := `header
0: 00000000000000000000000000000000:01BB 0:0 0A
1: 00000000000000000000000001000000:01BC 0:0 0A
2: 0000000000000000FFFF00000100007F:01BD 0:0 0A
`
	services, err = ParseTCP(strings.NewReader(ipv6), true, binary.LittleEndian)
	if err != nil || len(services) != 1 || services[0].Address != "::" || services[0].Port != 443 {
		t.Fatalf("IPv6 services=%+v err=%v", services, err)
	}
	services, err = ParseTCP(strings.NewReader("header\n0: C0A80101:0016 0:0 0A\n"), false, binary.BigEndian)
	if err != nil || len(services) != 1 || services[0].Address != "192.168.1.1" {
		t.Fatalf("big endian: %+v %v", services, err)
	}
	for _, invalid := range []string{"", "header\nbroken", "header\n0: garbage:0016 0:0 0A", "header\n0: 00000000:FFFFF 0:0 0A"} {
		if _, err := ParseTCP(strings.NewReader(invalid), false, binary.LittleEndian); err == nil {
			t.Errorf("accepted malformed table %q", invalid)
		}
	}
}

func TestDockerPublishedPorts(t *testing.T) {
	var requested atomic.Value
	var body atomic.Value
	body.Store(`[{"Names":["/grafana"],"Image":"grafana/grafana:latest","Labels":{"org.opencontainers.image.title":"Grafana\n Dashboard","private.secret":"not-for-browser"},"Ports":[
		{"IP":"0.0.0.0","PublicPort":3000,"Type":"tcp"},
		{"IP":"::","PublicPort":3000,"Type":"tcp"},
		{"IP":"127.0.0.1","PublicPort":4000,"Type":"tcp"},
		{"IP":"::ffff:127.0.0.1","PublicPort":4001,"Type":"tcp"},
		{"PrivatePort":5000,"Type":"tcp"},
		{"IP":"0.0.0.0","PublicPort":53,"Type":"udp"}]}]`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested.Store(r.URL.RequestURI())
		fmt.Fprint(w, body.Load().(string))
	}))
	defer server.Close()
	result := Docker(context.Background(), server.URL)
	if result.Err != nil || len(result.Services) != 2 || result.Services[0].Name != "grafana" || requested.Load() != "/containers/json" {
		t.Fatalf("result=%+v requested=%s", result, requested.Load())
	}
	for _, service := range result.Services {
		if service.Image != "grafana/grafana:latest" || service.DockerHint != "Grafana Dashboard" || service.API || service.Application != "" {
			t.Fatalf("Docker metadata mistaken for port identification: %+v", service)
		}
	}
	for _, invalid := range []string{"null", `{"wrong":"shape"}`, "[] trailing"} {
		body.Store(invalid)
		if result := Docker(context.Background(), server.URL); result.Err == nil {
			t.Errorf("accepted invalid Docker body: %s", invalid)
		}
	}
}

func TestProbeHTTPAndHTTPS(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html><TITLE>  Mein &amp; Tool\n</TITLE></html>")
	})
	for _, tls := range []bool{false, true} {
		var server *httptest.Server
		scheme := "http"
		if tls {
			server = httptest.NewTLSServer(handler)
			scheme = "https"
		} else {
			server = httptest.NewServer(handler)
		}
		host, portString, _ := net.SplitHostPort(server.Listener.Addr().String())
		port, _ := strconv.Atoi(portString)
		result := Probe(context.Background(), host, port, time.Second)
		server.Close()
		if result.Scheme != scheme || result.Title != "Mein & Tool" {
			t.Fatalf("probe=%+v want scheme=%s", result, scheme)
		}
	}
}

func TestProbeDoesNotFollowRedirectsOrRemoteAddresses(t *testing.T) {
	var visited atomic.Int32
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		visited.Add(1)
	}))
	defer destination.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusFound)
	}))
	defer redirect.Close()
	host, portString, _ := net.SplitHostPort(redirect.Listener.Addr().String())
	port, _ := strconv.Atoi(portString)
	if result := Probe(context.Background(), host, port, time.Second); result.Scheme != "http" || visited.Load() != 0 {
		t.Fatalf("result=%+v visits=%d", result, visited.Load())
	}
	if result := Probe(context.Background(), "203.0.113.99", port, time.Second); result.Scheme != "" {
		t.Fatalf("remote probe: %+v", result)
	}
}

func TestProbeTimeoutAndPlainTCP(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 2 {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(100 * time.Millisecond))
			ioBuf := make([]byte, 4096)
			conn.Read(ioBuf)
			time.Sleep(60 * time.Millisecond)
			conn.Close()
		}
	}()
	start := time.Now()
	port := listener.Addr().(*net.TCPAddr).Port
	if result := Probe(context.Background(), "127.0.0.1", port, 25*time.Millisecond); result.Scheme != "" {
		t.Fatalf("plain TCP misidentified: %+v", result)
	}
	if time.Since(start) > time.Second {
		t.Fatal("probe exceeded time limit")
	}
	<-done
}

func TestTitleBoundsAndIncompleteMarkup(t *testing.T) {
	if title := ReadTitle(strings.NewReader("<title>" + strings.Repeat("x", 300) + "</title>")); len(title) != 160 {
		t.Fatalf("title length: %d", len(title))
	}
	if title := ReadTitle(strings.NewReader("<title>unfinished")); title != "" {
		t.Fatal(title)
	}
}
