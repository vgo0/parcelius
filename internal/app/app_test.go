package app

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// TestNew tests App constructor.
func TestNew(t *testing.T) {
	app := New()

	if app == nil {
		t.Fatal("New() returned nil")
	}

	if app.cfg.AppName == "" {
		t.Error("cfg.AppName is empty")
	}
}

// TestOptionsDefaults tests Options struct defaults.
func TestOptionsDefaults(t *testing.T) {
	opts := Options{
		Query:      "test",
		EnableText: true,
	}

	// Check that nil writers don't cause immediate issues
	if opts.Stdout != nil {
		t.Error("Stdout should be nil by default")
	}
	if opts.Stderr != nil {
		t.Error("Stderr should be nil by default")
	}
}

// TestOptionsFieldValues tests Options struct field assignments.
func TestOptionsFieldValues(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	opts := Options{
		Query:               "test-query",
		EnableText:          true,
		EnableJSON:          true,
		TextFilePath:        "/tmp/text.txt",
		JSONFilePath:        "/tmp/json.json",
		JSONFormat:          "jsonl",
		PrintURL:            true,
		ParamPattern:        "api_key",
		ValuePattern:        "secret",
		WaitBetweenRequests: 500 * time.Millisecond,
		OnlyRequests:        true,
		AggressiveScanning:  true,
		Stdout:              stdout,
		Stderr:              stderr,
	}

	if opts.Query != "test-query" {
		t.Errorf("Query = %q, want %q", opts.Query, "test-query")
	}
	if !opts.EnableText {
		t.Error("EnableText should be true")
	}
	if !opts.EnableJSON {
		t.Error("EnableJSON should be true")
	}
	if opts.TextFilePath != "/tmp/text.txt" {
		t.Errorf("TextFilePath = %q, want %q", opts.TextFilePath, "/tmp/text.txt")
	}
	if opts.JSONFilePath != "/tmp/json.json" {
		t.Errorf("JSONFilePath = %q, want %q", opts.JSONFilePath, "/tmp/json.json")
	}
	if opts.JSONFormat != "jsonl" {
		t.Errorf("JSONFormat = %q, want %q", opts.JSONFormat, "jsonl")
	}
	if !opts.PrintURL {
		t.Error("PrintURL should be true")
	}
	if opts.ParamPattern != "api_key" {
		t.Errorf("ParamPattern = %q, want %q", opts.ParamPattern, "api_key")
	}
	if opts.ValuePattern != "secret" {
		t.Errorf("ValuePattern = %q, want %q", opts.ValuePattern, "secret")
	}
	if opts.WaitBetweenRequests != 500*time.Millisecond {
		t.Errorf("WaitBetweenRequests = %v, want %v", opts.WaitBetweenRequests, 500*time.Millisecond)
	}
	if !opts.OnlyRequests {
		t.Error("OnlyRequests should be true")
	}
	if !opts.AggressiveScanning {
		t.Error("AggressiveScanning should be true")
	}
	if opts.Stdout != stdout {
		t.Error("Stdout not set correctly")
	}
	if opts.Stderr != stderr {
		t.Error("Stderr not set correctly")
	}
}

// TestAppConfigLoad tests that app configuration is loaded correctly.
func TestAppConfigLoad(t *testing.T) {
	app := New()

	// Check that config has expected defaults from config package
	if app.cfg.AppName == "" {
		t.Error("AppName should not be empty")
	}
	if app.cfg.APIBaseURL == "" {
		t.Error("APIBaseURL should not be empty")
	}
}

// TestOptionsReporterCombinations tests reporter option combinations.
func TestOptionsReporterCombinations(t *testing.T) {
	tests := []struct {
		name       string
		enableText bool
		enableJSON bool
		jsonOut    string
		valid      bool
	}{
		{"text only", true, false, "", true},
		{"json only", false, true, "", true},
		{"both with json-out", true, true, "/tmp/out.json", true},
		{"both without json-out", true, true, "", false}, // Would conflict on stdout
		{"neither", false, false, "", true},              // Defaults to text
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := Options{
				Query:        "test",
				EnableText:   tt.enableText,
				EnableJSON:   tt.enableJSON,
				JSONFilePath: tt.jsonOut,
				Stdout:       &bytes.Buffer{},
				Stderr:       &bytes.Buffer{},
			}

			// Validate the logic that would be applied
			enableText := opts.EnableText
			enableJSON := opts.EnableJSON

			// If neither enabled, would default to text
			if !enableText && !enableJSON {
				enableText = true
			}

			// Check for invalid combination
			wouldConflict := enableText && enableJSON && opts.JSONFilePath == ""

			if tt.valid && wouldConflict {
				t.Errorf("expected valid combination but got conflict")
			}
			if !tt.valid && !wouldConflict {
				t.Errorf("expected invalid combination but got no conflict")
			}
		})
	}
}

// TestOptionsJSONFormatValues tests valid JSON format values.
func TestOptionsJSONFormatValues(t *testing.T) {
	validFormats := []string{"json", "jsonl"}

	for _, format := range validFormats {
		t.Run(format, func(t *testing.T) {
			opts := Options{
				Query:      "test",
				EnableJSON: true,
				JSONFormat: format,
			}

			if opts.JSONFormat != format {
				t.Errorf("JSONFormat = %q, want %q", opts.JSONFormat, format)
			}
		})
	}
}

// TestOptionsPatternValidation tests regex pattern field handling.
func TestOptionsPatternValidation(t *testing.T) {
	tests := []struct {
		name         string
		paramPattern string
		valuePattern string
	}{
		{"empty patterns", "", ""},
		{"param pattern only", "api_key|secret", ""},
		{"value pattern only", "", "Bearer.*"},
		{"both patterns", "password", "[A-Za-z0-9]{32}"},
		{"complex regex", "(?i)api.?key", "\\d{4}-\\d{4}"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := Options{
				Query:        "test",
				EnableText:   true,
				ParamPattern: tt.paramPattern,
				ValuePattern: tt.valuePattern,
			}

			if opts.ParamPattern != tt.paramPattern {
				t.Errorf("ParamPattern = %q, want %q", opts.ParamPattern, tt.paramPattern)
			}
			if opts.ValuePattern != tt.valuePattern {
				t.Errorf("ValuePattern = %q, want %q", opts.ValuePattern, tt.valuePattern)
			}
		})
	}
}

// TestOptionsWaitDurations tests wait duration options.
func TestOptionsWaitDurations(t *testing.T) {
	durations := []time.Duration{
		0,
		100 * time.Millisecond,
		250 * time.Millisecond,
		1 * time.Second,
		5 * time.Second,
	}

	for _, d := range durations {
		t.Run(d.String(), func(t *testing.T) {
			opts := Options{
				Query:               "test",
				EnableText:          true,
				WaitBetweenRequests: d,
			}

			if opts.WaitBetweenRequests != d {
				t.Errorf("WaitBetweenRequests = %v, want %v", opts.WaitBetweenRequests, d)
			}
		})
	}
}

// TestOptionsScanModes tests scan mode options.
func TestOptionsScanModes(t *testing.T) {
	tests := []struct {
		name       string
		onlyReqs   bool
		aggressive bool
	}{
		{"default mode", false, false},
		{"only requests", true, false},
		{"aggressive", false, true},
		{"both (onlyRequests takes precedence)", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := Options{
				Query:              "test",
				EnableText:         true,
				OnlyRequests:       tt.onlyReqs,
				AggressiveScanning: tt.aggressive,
			}

			if opts.OnlyRequests != tt.onlyReqs {
				t.Errorf("OnlyRequests = %v, want %v", opts.OnlyRequests, tt.onlyReqs)
			}
			if opts.AggressiveScanning != tt.aggressive {
				t.Errorf("AggressiveScanning = %v, want %v", opts.AggressiveScanning, tt.aggressive)
			}
		})
	}
}

// TestOptionsFilePaths tests file path options.
func TestOptionsFilePaths(t *testing.T) {
	tests := []struct {
		name    string
		textOut string
		jsonOut string
		hasText bool
		hasJSON bool
	}{
		{"no files", "", "", false, false},
		{"text file only", "/tmp/text.txt", "", true, false},
		{"json file only", "", "/tmp/json.json", false, true},
		{"both files", "/tmp/text.txt", "/tmp/json.json", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := Options{
				Query:        "test",
				EnableText:   true,
				TextFilePath: tt.textOut,
				JSONFilePath: tt.jsonOut,
			}

			hasTextFile := opts.TextFilePath != ""
			hasJSONFile := opts.JSONFilePath != ""

			if hasTextFile != tt.hasText {
				t.Errorf("hasTextFile = %v, want %v", hasTextFile, tt.hasText)
			}
			if hasJSONFile != tt.hasJSON {
				t.Errorf("hasJSONFile = %v, want %v", hasJSONFile, tt.hasJSON)
			}
		})
	}
}

// TestOptionsQuery tests query string handling.
func TestOptionsQuery(t *testing.T) {
	queries := []string{
		"api_key",
		"jwt",
		"Bearer",
		"password",
		"secret key",
		"Authorization: Bearer",
		`"api_key": "value"`,
	}

	for _, q := range queries {
		t.Run(q, func(t *testing.T) {
			opts := Options{
				Query:      q,
				EnableText: true,
			}

			if opts.Query != q {
				t.Errorf("Query = %q, want %q", opts.Query, q)
			}
		})
	}
}

// TestInvalidRegexPatterns tests that invalid regex patterns are detectable.
func TestInvalidRegexPatterns(t *testing.T) {
	invalidPatterns := []string{
		"[invalid",
		"(unclosed",
		"*invalid",
		"(?invalid)",
		"\\",
	}

	for _, pattern := range invalidPatterns {
		t.Run(pattern, func(t *testing.T) {
			// These patterns would fail regex compilation
			// We can test that they're stored correctly (validation happens at runtime)
			opts := Options{
				Query:        "test",
				ParamPattern: pattern,
			}

			if opts.ParamPattern != pattern {
				t.Errorf("ParamPattern = %q, want %q", opts.ParamPattern, pattern)
			}
		})
	}
}

// TestAppNewMultipleTimes tests that New() can be called multiple times.
func TestAppNewMultipleTimes(t *testing.T) {
	apps := make([]*App, 5)

	for i := range apps {
		apps[i] = New()
		if apps[i] == nil {
			t.Fatalf("New() returned nil on call %d", i+1)
		}
	}

	// Each app should be independent
	for i, app := range apps {
		if app.cfg.AppName == "" {
			t.Errorf("app[%d].cfg.AppName is empty", i)
		}
	}
}

// TestOptionsWriterTypes tests that different writer types can be assigned.
func TestOptionsWriterTypes(t *testing.T) {
	// Test with bytes.Buffer
	buf := &bytes.Buffer{}
	opts := Options{
		Query:  "test",
		Stdout: buf,
		Stderr: buf,
	}

	if opts.Stdout != buf {
		t.Error("Stdout should be set to buffer")
	}
	if opts.Stderr != buf {
		t.Error("Stderr should be set to buffer")
	}

	// Writers should be usable
	n, err := opts.Stdout.Write([]byte("test"))
	if err != nil {
		t.Errorf("Write failed: %v", err)
	}
	if n != 4 {
		t.Errorf("Write returned %d, want 4", n)
	}

	if !strings.Contains(buf.String(), "test") {
		t.Error("buffer should contain 'test'")
	}
}
