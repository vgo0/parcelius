package config

import (
	"testing"
	"time"
)

// TestLoad tests that Load returns expected default configuration.
func TestLoad(t *testing.T) {
	cfg := Load()

	// Test app metadata
	if cfg.AppName != "Parcelius" {
		t.Errorf("AppName = %q, want %q", cfg.AppName, "Parcelius")
	}

	if cfg.Version != "0.1.0" {
		t.Errorf("Version = %q, want %q", cfg.Version, "0.1.0")
	}

	if cfg.APIBaseURL != "https://www.postman.com/_api/ws/proxy" {
		t.Errorf("APIBaseURL = %q, want %q", cfg.APIBaseURL, "https://www.postman.com/_api/ws/proxy")
	}

	// Test HTTP config
	if cfg.HTTP.Timeout != 30*time.Second {
		t.Errorf("HTTP.Timeout = %v, want %v", cfg.HTTP.Timeout, 30*time.Second)
	}

	// Test default headers exist
	requiredHeaders := []string{
		"Accept",
		"Accept-Language",
		"Accept-Encoding",
		"Content-Type",
		"User-Agent",
		"Origin",
		"Referer",
	}

	for _, header := range requiredHeaders {
		if _, ok := cfg.HTTP.DefaultHeaders[header]; !ok {
			t.Errorf("missing required header: %q", header)
		}
	}
}

// TestHTTPConfigDefaults tests HTTP configuration values.
func TestHTTPConfigDefaults(t *testing.T) {
	cfg := Load()

	// Verify specific header values
	tests := []struct {
		header string
		want   string
	}{
		{"Content-Type", "application/json"},
		{"Origin", "https://www.postman.com"},
		{"Referer", "https://www.postman.com/"},
		{"DNT", "1"},
		{"Cache-Control", "no-cache"},
	}

	for _, tt := range tests {
		t.Run(tt.header, func(t *testing.T) {
			got := cfg.HTTP.DefaultHeaders[tt.header]
			if got != tt.want {
				t.Errorf("%s = %q, want %q", tt.header, got, tt.want)
			}
		})
	}
}

// TestConfigStructFields tests that all Config fields are populated.
func TestConfigStructFields(t *testing.T) {
	cfg := Load()

	if cfg.AppName == "" {
		t.Error("AppName is empty")
	}
	if cfg.Version == "" {
		t.Error("Version is empty")
	}
	if cfg.APIBaseURL == "" {
		t.Error("APIBaseURL is empty")
	}
	if cfg.HTTP.Timeout <= 0 {
		t.Error("HTTP.Timeout is not positive")
	}
	if len(cfg.HTTP.DefaultHeaders) == 0 {
		t.Error("HTTP.DefaultHeaders is empty")
	}
}

// TestConfigConsistency tests that calling Load multiple times returns consistent results.
func TestConfigConsistency(t *testing.T) {
	cfg1 := Load()
	cfg2 := Load()

	if cfg1.AppName != cfg2.AppName {
		t.Error("AppName inconsistent across Load() calls")
	}
	if cfg1.Version != cfg2.Version {
		t.Error("Version inconsistent across Load() calls")
	}
	if cfg1.APIBaseURL != cfg2.APIBaseURL {
		t.Error("APIBaseURL inconsistent across Load() calls")
	}
	if cfg1.HTTP.Timeout != cfg2.HTTP.Timeout {
		t.Error("HTTP.Timeout inconsistent across Load() calls")
	}
}

// TestUserAgentFormat tests that User-Agent has expected format.
func TestUserAgentFormat(t *testing.T) {
	cfg := Load()
	ua := cfg.HTTP.DefaultHeaders["User-Agent"]

	if ua == "" {
		t.Fatal("User-Agent is empty")
	}

	// Should look like a browser user agent
	if len(ua) < 10 {
		t.Error("User-Agent seems too short")
	}
}
