package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Host             string
	Port             string
	RegistryPath     string
	StaticAssetsPath string
	NPMAPIURL        string
	NPMIdentity      string
	NPMSecret        string
}

func Load() (Config, error) {
	cfg := Config{
		Host:             envOr("HOST", "127.0.0.1"),
		Port:             envOr("PORT", "8080"),
		RegistryPath:     envOr("WEBSITES_REGISTRY_PATH", "/home/stuserver/data/websites.json"),
		StaticAssetsPath: envOr("STATIC_ASSETS_PATH", "static"),
		NPMAPIURL:        envOr("NPM_API_URL", ""),
		NPMIdentity:      envOr("NPM_IDENTITY", ""),
		NPMSecret:        os.Getenv("NPM_SECRET"),
	}

	if strings.TrimSpace(cfg.Host) == "" || strings.ContainsAny(cfg.Host, " \t\r\n") {
		return Config{}, fmt.Errorf("HOST must be a non-empty hostname or IP address")
	}
	port, err := strconv.Atoi(cfg.Port)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("PORT must be an integer from 1 to 65535")
	}
	if strings.TrimSpace(cfg.RegistryPath) == "" {
		return Config{}, fmt.Errorf("WEBSITES_REGISTRY_PATH must not be empty")
	}
	if strings.TrimSpace(cfg.StaticAssetsPath) == "" {
		return Config{}, fmt.Errorf("STATIC_ASSETS_PATH must not be empty")
	}
	if cfg.NPMAPIURL != "" || cfg.NPMIdentity != "" || cfg.NPMSecret != "" {
		if cfg.NPMAPIURL == "" || cfg.NPMIdentity == "" || strings.TrimSpace(cfg.NPMSecret) == "" {
			return Config{}, fmt.Errorf("NPM_API_URL, NPM_IDENTITY and NPM_SECRET must all be set together")
		}
		apiURL, err := url.Parse(cfg.NPMAPIURL)
		if err != nil || (apiURL.Scheme != "http" && apiURL.Scheme != "https") || apiURL.Host == "" ||
			apiURL.User != nil || (apiURL.Path != "" && apiURL.Path != "/") || apiURL.RawQuery != "" || apiURL.Fragment != "" {
			return Config{}, fmt.Errorf("NPM_API_URL must be an HTTP(S) origin, such as http://127.0.0.1:81")
		}
		cfg.NPMAPIURL = strings.TrimSuffix(apiURL.String(), "/")
	}
	cfg.Host = strings.TrimPrefix(strings.TrimSuffix(cfg.Host, "]"), "[")
	if strings.Contains(cfg.Host, ":") && net.ParseIP(cfg.Host) == nil {
		return Config{}, fmt.Errorf("HOST must not include a port")
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}
