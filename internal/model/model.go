package model

import (
	"net"
	"strconv"
	"time"
)

type Service struct {
	Address     string    `json:"address"`
	Port        int       `json:"port"`
	Name        string    `json:"name"`
	Source      string    `json:"source"`
	Scheme      string    `json:"scheme,omitempty"`
	Protocol    string    `json:"protocol,omitempty"`
	Title       string    `json:"title,omitempty"`
	API         bool      `json:"api,omitempty"`
	DocsPath    string    `json:"docs_path,omitempty"`
	SchemaPath  string    `json:"schema_path,omitempty"`
	Kind        string    `json:"kind,omitempty"`
	Application string    `json:"application,omitempty"`
	Evidence    string    `json:"evidence,omitempty"`
	Image       string    `json:"image,omitempty"`
	DockerHint  string    `json:"docker_hint,omitempty"`
	Category    string    `json:"category"`
	URL         string    `json:"url,omitempty"`
	Stale       bool      `json:"stale"`
	ObservedAt  time.Time `json:"observed_at"`
}

func (s Service) Key() string {
	return net.JoinHostPort(s.Address, strconv.Itoa(s.Port))
}

type Result struct {
	Source   string
	Services []Service
	Err      error
}
