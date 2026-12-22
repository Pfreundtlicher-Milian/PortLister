package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/Pfreundtlicher-Milian/PortLister/internal/catalog"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/config"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/discovery"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/dockerproxy"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/model"
	"github.com/Pfreundtlicher-Milian/PortLister/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("PortLister", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) > 1 && os.Args[1] == "docker-proxy" {
		flags := flag.NewFlagSet("docker-proxy", flag.ContinueOnError)
		listen := flags.String("listen", ":2375", "Proxy-Adresse im isolierten Container")
		socket := flags.String("socket", "/var/run/docker.sock", "Docker-Unix-Socket")
		if err := flags.Parse(os.Args[2:]); err != nil {
			return err
		}
		return serve(*listen, dockerproxy.New(*socket))
	}
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		return healthcheck(os.Args[2:])
	}
	path := flag.String("config", "config.json", "Pfad zur JSON-Konfiguration")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unbekanntes Argument: %s", flag.Arg(0))
	}
	c, err := config.Load(*path)
	if err != nil {
		return err
	}
	if runtime.GOOS != "linux" {
		return errors.New("Diensterkennung benoetigt Linux; fuer Entwicklung go test ./... verwenden")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	cat := catalog.New(c, func(ctx context.Context) []model.Result {
		results := []model.Result{discovery.Linux("/proc/net")}
		if c.DockerURL != "" {
			results = append(results, discovery.Docker(ctx, c.DockerURL))
		}
		return results
	}, discovery.Probe)
	go cat.Run(ctx)
	slog.Warn("Betrieb ohne Anmeldung: Zugriff auf das Dashboard per LAN/VPN, Firewall oder Reverse Proxy begrenzen")
	return serveContext(ctx, cancel, c.Listen, server.New(cat))
}

func serve(address string, handler http.Handler) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return serveContext(ctx, cancel, address, handler)
}

func serveContext(ctx context.Context, cancel context.CancelFunc, address string, handler http.Handler) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		cancel()
		return err
	}
	srv := &http.Server{
		Addr: address, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.Serve(listener) }()
	slog.Info("HTTP-Server gestartet", "listen", address)
	select {
	case err := <-serverErr:
		cancel()
		return err
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		return srv.Shutdown(shutdown)
	}
}

func healthcheck(args []string) error {
	flags := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	path := flags.String("config", "/etc/portlister/config.json", "Konfiguration")
	explicitURL := flags.String("url", "", "Explizite interne Healthcheck-URL")
	if err := flags.Parse(args); err != nil {
		return err
	}
	target := *explicitURL
	if target == "" {
		c, err := config.Load(*path)
		if err != nil {
			return err
		}
		host, port, _ := net.SplitHostPort(c.Listen)
		ip := net.ParseIP(host)
		if host == "" || ip.IsUnspecified() {
			host = "127.0.0.1"
			if ip != nil && ip.To4() == nil {
				host = "::1"
			}
		}
		target = "http://" + net.JoinHostPort(host, port) + "/healthz"
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	response, err := client.Get(target)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent && response.StatusCode != http.StatusOK {
		return fmt.Errorf("Healthcheck: HTTP %d", response.StatusCode)
	}
	return nil
}
