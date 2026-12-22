package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Override struct {
	Port     int    `json:"port"`
	Address  string `json:"address,omitempty"`
	Name     string `json:"name,omitempty"`
	Category string `json:"category,omitempty"`
	URL      string `json:"url,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
}

type Config struct {
	Listen           string     `json:"listen"`
	RefreshSeconds   int        `json:"refresh_seconds"`
	ProbeTimeoutMS   int        `json:"probe_timeout_ms"`
	ProbeConcurrency int        `json:"probe_concurrency"`
	DockerURL        string     `json:"docker_url"`
	PublicBaseURL    string     `json:"public_base_url"`
	ExcludePorts     []int      `json:"exclude_ports"`
	Overrides        []Override `json:"overrides"`
}

func WebURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Opaque != "" {
		return errors.New("URL muss eine absolute HTTP-/HTTPS-Adresse ohne Zugangsdaten sein")
	}
	if strings.HasPrefix(u.Host, "[") && net.ParseIP(u.Hostname()) == nil {
		return errors.New("URL enthaelt eine ungueltige IPv6-Adresse")
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return errors.New("URL-Port muss zwischen 1 und 65535 liegen")
		}
	}
	return nil
}

func Load(path string) (Config, error) {
	c := Config{
		Listen: "0.0.0.0:8080", RefreshSeconds: 60, ProbeTimeoutMS: 1500,
		ProbeConcurrency: 16,
	}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	limited := &io.LimitedReader{R: f, N: (1 << 20) + 1}
	d := json.NewDecoder(limited)
	d.DisallowUnknownFields()
	target := &c
	if err := d.Decode(&target); err != nil {
		return c, fmt.Errorf("Konfiguration: %w", err)
	}
	if target == nil {
		return c, errors.New("Konfiguration muss ein JSON-Objekt sein, nicht null")
	}
	if err := d.Decode(new(any)); err != io.EOF || limited.N <= 0 {
		return c, errors.New("Konfiguration muss genau ein JSON-Objekt enthalten")
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 || (host != "" && net.ParseIP(host) == nil) {
		return errors.New("listen muss eine lokale IP-Adresse mit Port 1..65535 sein")
	}
	if c.RefreshSeconds < 5 || c.RefreshSeconds > 86400 || c.ProbeTimeoutMS < 100 || c.ProbeTimeoutMS > 10000 ||
		c.ProbeConcurrency < 1 || c.ProbeConcurrency > 64 {
		return errors.New("ungueltige Limits: refresh_seconds 5..86400, probe_timeout_ms 100..10000, probe_concurrency 1..64")
	}
	if c.DockerURL != "" {
		u, err := url.Parse(c.DockerURL)
		if err != nil || WebURL(c.DockerURL) != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			(u.Path != "" && u.Path != "/") || !net.ParseIP(u.Hostname()).IsLoopback() {
			return errors.New("docker_url muss eine HTTP-Loopback-Adresse des eingeschraenkten Proxys sein")
		}
	}
	if c.PublicBaseURL != "" {
		if err := WebURL(c.PublicBaseURL); err != nil {
			return fmt.Errorf("public_base_url: %w", err)
		}
		u, _ := url.Parse(c.PublicBaseURL)
		if u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("public_base_url darf keinen Unterpfad, Query oder Fragment enthalten")
		}
	}
	for _, p := range c.ExcludePorts {
		if p < 1 || p > 65535 {
			return errors.New("exclude_ports: Port ausserhalb 1..65535")
		}
	}
	for _, o := range c.Overrides {
		if o.Port < 1 || o.Port > 65535 || (o.Address != "" && net.ParseIP(o.Address) == nil) {
			return errors.New("override: gueltiger Port und optionale IP-Adresse erforderlich")
		}
		if o.URL != "" {
			if err := WebURL(o.URL); err != nil {
				return fmt.Errorf("override fuer Port %d: %w", o.Port, err)
			}
		}
	}
	return nil
}

func (c Config) RefreshInterval() time.Duration {
	return time.Duration(c.RefreshSeconds) * time.Second
}

func (c Config) Excluded(port int) bool {
	_, ownPort, _ := net.SplitHostPort(c.Listen)
	ownNumber, _ := strconv.Atoi(ownPort)
	if port == ownNumber {
		return true
	}
	if c.DockerURL != "" {
		u, _ := url.Parse(c.DockerURL)
		p := u.Port()
		if p == "" {
			p = "80"
		}
		proxyPort, _ := strconv.Atoi(p)
		if port == proxyPort {
			return true
		}
	}
	for _, p := range c.ExcludePorts {
		if p == port {
			return true
		}
	}
	return false
}
