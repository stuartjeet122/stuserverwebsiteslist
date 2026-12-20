package registry

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNPMCacheLoadsEnabledDomainsAndCachesResults(t *testing.T) {
	tokenRequests := 0
	hostRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tokens":
			tokenRequests++
			var credentials struct {
				Identity string `json:"identity"`
				Secret   string `json:"secret"`
			}
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&credentials) != nil ||
				credentials.Identity != "admin@example.com" || credentials.Secret != "test-secret" {
				http.Error(w, "invalid credentials request", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"token":"test-token"}`))
		case "/api/nginx/proxy-hosts":
			hostRequests++
			if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer test-token" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`[
				{"id":1,"domain_names":["one.example.com","www.example.com"],"enabled":true,"ssl_forced":false,"certificate_id":7},
				{"id":2,"domain_names":["disabled.example.com"],"enabled":false},
				{"id":3,"domain_names":["plain.example.com"],"enabled":true,"ssl_forced":false,"certificate_id":0},
				{"id":4,"domain_names":["*.example.com","bad/path"],"enabled":true},
				{"id":5,"domain_names":["forced.example.com"],"enabled":true,"ssl_forced":true}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cache, err := NewNPMCache(server.URL, "admin@example.com", "test-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	first := cache.Get()
	if len(first.Websites) != 4 || len(first.APIs) != 0 {
		t.Fatalf("unexpected discovered sites: %#v", first)
	}
	want := []struct {
		name string
		url  string
	}{
		{"one.example.com", "https://one.example.com"},
		{"www.example.com", "https://www.example.com"},
		{"plain.example.com", "http://plain.example.com"},
		{"forced.example.com", "https://forced.example.com"},
	}
	for i, expected := range want {
		entry := first.Websites[i]
		if entry.Name != expected.name || entry.URL != expected.url || entry.Type != "website" || !entry.Visible {
			t.Errorf("website %d = %#v; want name %q and URL %q", i, entry, expected.name, expected.url)
		}
		if entry.Status != "Enabled on NPM" {
			t.Errorf("website %d status = %q; want enabled-on-NPM status", i, entry.Status)
		}
		if i < 2 && (len(entry.Tags) != 1 || entry.Tags[0] != "HTTPS") {
			t.Errorf("website %d tags = %#v; want HTTPS metadata", i, entry.Tags)
		}
		if i == 2 && len(entry.Tags) != 0 {
			t.Errorf("plain HTTP website tags = %#v; want none", entry.Tags)
		}
		if i == 3 && (len(entry.Tags) != 2 || entry.Tags[0] != "HTTPS" || entry.Tags[1] != "HTTPS redirect") {
			t.Errorf("HTTPS-forced website tags = %#v; want HTTPS metadata", entry.Tags)
		}
	}

	second := cache.Get()
	if len(second.Websites) != 4 || tokenRequests != 1 || hostRequests != 1 {
		t.Fatalf("NPM results were not cached: websites=%d, token requests=%d, host requests=%d",
			len(second.Websites), tokenRequests, hostRequests)
	}
}

func TestNPMCacheServesLastValidDataWhenRefreshFails(t *testing.T) {
	fail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tokens" {
			_, _ = w.Write([]byte(`{"token":"test-token"}`))
			return
		}
		if fail {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`[{"id":1,"domain_names":["site.example.com"],"enabled":true}]`))
	}))
	defer server.Close()

	cache, err := NewNPMCache(server.URL, "admin@example.com", "test-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := cache.Get(); len(got.Websites) != 1 {
		t.Fatalf("initial NPM load has %d websites; want 1", len(got.Websites))
	}

	fail = true
	cache.refreshInterval = -time.Second
	got := cache.Get()
	if len(got.Websites) != 1 || got.Websites[0].Name != "site.example.com" {
		t.Fatalf("failed refresh did not retain last valid data: %#v", got)
	}
}

func TestValidNPMDomainRejectsUnsafeValues(t *testing.T) {
	for _, domain := range []string{"", "*.example.com", "example.com/path", "example.com:8080", "example.com:", "evil@example.com", "bad host.example.com"} {
		if validNPMDomain(domain) {
			t.Errorf("validNPMDomain(%q) = true; want false", domain)
		}
	}
	for _, domain := range []string{"example.com", "192.0.2.1"} {
		if !validNPMDomain(domain) {
			t.Errorf("validNPMDomain(%q) = false; want true", domain)
		}
	}
}

func TestNPMCacheLogsFailuresWithoutExposingCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "authentication failed", http.StatusUnauthorized)
	}))
	defer server.Close()

	var logOutput strings.Builder
	logger := slog.New(slog.NewTextHandler(&logOutput, nil))
	cache, err := NewNPMCache(server.URL, "admin@example.com", "secret-value", logger)
	if err != nil {
		t.Fatal(err)
	}
	cache.Get()
	if strings.Contains(logOutput.String(), "secret-value") {
		t.Fatal("NPM secret was included in logs")
	}
}
