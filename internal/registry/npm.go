package registry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

const (
	npmRefreshInterval = 30 * time.Second
	npmMaxResponseSize = 4 << 20
)

type NPMCache struct {
	apiURL          *url.URL
	identity        string
	secret          string
	client          *http.Client
	logger          *slog.Logger
	mu              sync.Mutex
	data            Registry
	checked         bool
	lastRefresh     time.Time
	refreshInterval time.Duration
}

type npmProxyHost struct {
	ID            int      `json:"id"`
	DomainNames   []string `json:"domain_names"`
	Enabled       bool     `json:"enabled"`
	SSLForced     bool     `json:"ssl_forced"`
	CertificateID *int     `json:"certificate_id"`
}

func NewNPMCache(apiURL, identity, secret string, logger *slog.Logger) (*NPMCache, error) {
	if logger == nil {
		logger = slog.Default()
	}
	parsedURL, err := url.Parse(apiURL)
	if err != nil {
		return nil, fmt.Errorf("parse NPM API URL: %w", err)
	}
	if (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" ||
		parsedURL.User != nil || (parsedURL.Path != "" && parsedURL.Path != "/") ||
		parsedURL.RawQuery != "" || parsedURL.Fragment != "" {
		return nil, fmt.Errorf("NPM API URL must be an HTTP(S) origin")
	}
	return &NPMCache{
		apiURL:   parsedURL,
		identity: identity,
		secret:   secret,
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		logger:          logger,
		data:            emptyRegistry(),
		refreshInterval: npmRefreshInterval,
	}, nil
}

func (c *NPMCache) Get() Registry {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.checked && time.Since(c.lastRefresh) < c.refreshInterval {
		return clone(c.data)
	}
	c.checked = true
	c.lastRefresh = time.Now()

	data, err := c.fetch()
	if err != nil {
		c.logger.Warn("Nginx Proxy Manager sync failed; serving last valid data", "error", err)
		return clone(c.data)
	}

	c.data = data
	c.logger.Info("Nginx Proxy Manager hosts loaded", "websites", len(data.Websites))
	return clone(c.data)
}

func (c *NPMCache) fetch() (Registry, error) {
	var tokenResponse struct {
		Token string `json:"token"`
	}
	if err := c.request("/api/tokens", http.MethodPost, "", struct {
		Identity string `json:"identity"`
		Secret   string `json:"secret"`
	}{Identity: c.identity, Secret: c.secret}, &tokenResponse); err != nil {
		return Registry{}, fmt.Errorf("authenticate: %w", err)
	}
	if strings.TrimSpace(tokenResponse.Token) == "" {
		return Registry{}, fmt.Errorf("authenticate: NPM returned an empty token")
	}

	var hosts []npmProxyHost
	if err := c.request("/api/nginx/proxy-hosts", http.MethodGet, tokenResponse.Token, nil, &hosts); err != nil {
		return Registry{}, fmt.Errorf("list proxy hosts: %w", err)
	}
	return registryFromNPMHosts(hosts), nil
}

func (c *NPMCache) request(endpoint, method, token string, body, result interface{}) error {
	requestURL := *c.apiURL
	requestURL.Path = path.Join(requestURL.Path, endpoint)

	var requestBody io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		requestBody = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, requestURL.String(), requestBody)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("NPM returned HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, npmMaxResponseSize+1))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if len(data) > npmMaxResponseSize {
		return fmt.Errorf("NPM response exceeds maximum size")
	}
	if err := json.Unmarshal(data, result); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}
	return nil
}

func registryFromNPMHosts(hosts []npmProxyHost) Registry {
	result := emptyRegistry()
	for _, host := range hosts {
		if !host.Enabled {
			continue
		}
		scheme := "http"
		if host.SSLForced || (host.CertificateID != nil && *host.CertificateID > 0) {
			scheme = "https"
		}
		for domainIndex, domain := range host.DomainNames {
			domain = strings.TrimSpace(domain)
			if !validNPMDomain(domain) {
				continue
			}
			tags := make([]string, 0, 2)
			if scheme == "https" {
				tags = append(tags, "HTTPS")
			}
			if host.SSLForced {
				tags = append(tags, "HTTPS redirect")
			}
			result.Websites = append(result.Websites, Entry{
				ID:          fmt.Sprintf("npm-proxy-%d-%d", host.ID, domainIndex),
				Type:        "website",
				Name:        domain,
				Description: "Discovered from Nginx Proxy Manager.",
				Category:    "Hosted websites",
				Tags:        tags,
				URL:         (&url.URL{Scheme: scheme, Host: domain}).String(),
				Visible:     true,
				Status:      "Enabled on NPM",
				Order:       len(result.Websites) + 1,
			})
		}
	}
	return result
}

func validNPMDomain(domain string) bool {
	if domain == "" || strings.ContainsAny(domain, " \t\r\n*") {
		return false
	}
	parsed, err := url.Parse("//" + domain)
	if err != nil || parsed.Host != domain || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	if parsed.Port() != "" {
		return false
	}
	host := parsed.Hostname()
	if net.ParseIP(host) != nil {
		return true
	}
	return parsed.Host == host && strings.Contains(host, ".")
}
