package config

import (
	"strings"
	"testing"
)

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"HOST", "PORT", "STATIC_ASSETS_PATH",
		"NPM_API_URL", "NPM_IDENTITY", "NPM_SECRET",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadNPMConfiguration(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("NPM_API_URL", "http://127.0.0.1:81")
	t.Setenv("NPM_IDENTITY", "admin@example.com")
	t.Setenv("NPM_SECRET", " test-secret ")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.NPMAPIURL != "http://127.0.0.1:81" || cfg.NPMIdentity != "admin@example.com" || cfg.NPMSecret != " test-secret " {
		t.Fatalf("unexpected NPM configuration: %#v", cfg)
	}
}

func TestLoadRejectsIncompleteNPMConfiguration(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("NPM_API_URL", "http://127.0.0.1:81")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "must all be set") {
		t.Fatalf("Load() error = %v; want incomplete NPM configuration error", err)
	}
}

func TestLoadRequiresNPMConfiguration(t *testing.T) {
	clearConfigEnv(t)

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "must all be set") {
		t.Fatalf("Load() error = %v; want required NPM configuration error", err)
	}
}

func TestLoadRejectsNPMURLWithPath(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("NPM_API_URL", "http://127.0.0.1:81/npm")
	t.Setenv("NPM_IDENTITY", "admin@example.com")
	t.Setenv("NPM_SECRET", "test-secret")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "NPM_API_URL must be an HTTP(S) origin") {
		t.Fatalf("Load() error = %v; want invalid NPM URL error", err)
	}
}
