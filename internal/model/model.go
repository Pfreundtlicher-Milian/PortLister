package model

import (
	"net"
	"strconv"
	"time"
)

type Service struct {
	Address    string    `json:"address"`
	Port       int       `json:"port"`
	Name       string    `json:"name"`
	Source     string    `json:"source"`
	Scheme     string    `json:"scheme,omitempty"`
	Protocol   string    `json:"protocol,omitempty"`
	Title      string    `json:"title,omitempty"`
	Category   string    `json:"category"`
	URL        string    `json:"url,omitempty"`
	Stale      bool      `json:"stale"`
	ObservedAt time.Time `json:"observed_at"`
}

func (s Service) Key() string {
	return net.JoinHostPort(s.Address, strconv.Itoa(s.Port))
}

type Result struct {
	Source   string
	Services []Service
	Err      error
}
