package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRejectsUnsafeOrAmbiguousConfig(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{"unknown key", `{"typo":1}`},
		{"null", `null`},
		{"trailing data", `{} {}`},
		{"bad listen", `{"listen":"host:8080"}`},
		{"remote Docker", `{"docker_url":"http://192.0.2.1:2375"}`},
		{"Docker query", `{"docker_url":"http://127.0.0.1:2375?all=1"}`},
		{"bad interval", `{"refresh_seconds":0}`},
		{"script URL", `{"overrides":[{"port":3000,"url":"javascript:alert(1)"}]}`},
		{"oversized URL port", `{"overrides":[{"port":3000,"url":"http://server:99999"}]}`},
		{"invalid IPv6 URL", `{"public_base_url":"http://[invalid]"}`},
		{"URL credentials", `{"public_base_url":"https://user:password@server"}`},
		{"proxy subpath", `{"public_base_url":"https://server/tools"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.json), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	c, err := Load(filepath.Join("..", "..", "config.example.json"))
	if err != nil || c.RefreshSeconds != 60 {
		t.Fatalf("example configuration: %+v %v", c, err)
	}
}
