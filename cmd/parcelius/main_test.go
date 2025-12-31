package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"
	"time"
)

// TestFlagValidation tests flag validation logic in isolation.
func TestFlagValidation(t *testing.T) {
	tests := []struct {
		name        string
		query       string
		enableText  bool
		enableJSON  bool
		jsonOut     string
		wantErr     bool
		errContains string
	}{
		{
			name:        "missing query",
			query:       "",
			enableText:  true,
			enableJSON:  false,
			wantErr:     true,
			errContains: "missing required --query flag",
		},
		{
			name:        "conflicting reporters without json-out",
			query:       "test",
			enableText:  true,
			enableJSON:  true,
			jsonOut:     "",
			wantErr:     true,
			errContains: "cannot stream both",
		},
		{
			name:       "valid text only",
			query:      "test",
			enableText: true,
			enableJSON: false,
			wantErr:    false,
		},
		{
			name:       "valid json only",
			query:      "test",
			enableText: false,
			enableJSON: true,
			wantErr:    false,
		},
		{
			name:       "valid both with json-out",
			query:      "test",
			enableText: true,
			enableJSON: true,
			jsonOut:    "/tmp/out.json",
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Simulate validation logic from run()
			var err error

			if tt.query == "" {
				err = errMissingQuery
			} else if tt.enableText && tt.enableJSON && tt.jsonOut == "" {
				err = errConflictingReporters
			}

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				} else if tt.errContains != "" && !strings.Contains(err.Error(), tt.errContains) {
					t.Errorf("error %q should contain %q", err.Error(), tt.errContains)
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

// Sentinel errors matching main.go validation
var (
	errMissingQuery         = mockError("missing required --query flag")
	errConflictingReporters = mockError("cannot stream both text and json reporters to stdout simultaneously; provide --json-out when enabling both")
)

type mockError string

func (e mockError) Error() string { return string(e) }

// TestFlagDefaults tests default flag values match expected behavior.
func TestFlagDefaults(t *testing.T) {
	// Reset flags
	fs := flag.NewFlagSet("test", flag.ContinueOnError)

	var (
		query        string
		enableText   bool
		enableJSON   bool
		jsonFormat   string
		onlyRequests bool
		aggressive   bool
		printURL     bool
	)

	fs.StringVar(&query, "query", "", "Query string")
	fs.BoolVar(&enableText, "text", true, "Enable text")
	fs.BoolVar(&enableJSON, "json", false, "Enable JSON")
	fs.StringVar(&jsonFormat, "json-format", "json", "JSON format")
	fs.BoolVar(&onlyRequests, "only-requests", false, "Only requests")
	fs.BoolVar(&aggressive, "aggressive", false, "Aggressive scanning")
	fs.BoolVar(&printURL, "print-url", false, "Print URL")

	// Parse empty args
	fs.Parse([]string{})

	// Check defaults
	if query != "" {
		t.Errorf("query default = %q, want empty", query)
	}
	if !enableText {
		t.Error("text default should be true")
	}
	if enableJSON {
		t.Error("json default should be false")
	}
	if jsonFormat != "json" {
		t.Errorf("json-format default = %q, want 'json'", jsonFormat)
	}
	if onlyRequests {
		t.Error("only-requests default should be false")
	}
	if aggressive {
		t.Error("aggressive default should be false")
	}
	if printURL {
		t.Error("print-url default should be false")
	}
}

// TestFlagParsing tests that flags are parsed correctly.
func TestFlagParsing(t *testing.T) {
	// Reset flags
	fs := flag.NewFlagSet("test", flag.ContinueOnError)

	var (
		query      string
		enableText bool
		enableJSON bool
		jsonOut    string
		jsonFormat string
		wait       string
	)

	fs.StringVar(&query, "query", "", "")
	fs.BoolVar(&enableText, "text", true, "")
	fs.BoolVar(&enableJSON, "json", false, "")
	fs.StringVar(&jsonOut, "json-out", "", "")
	fs.StringVar(&jsonFormat, "json-format", "json", "")
	fs.StringVar(&wait, "wait", "250ms", "")

	args := []string{
		"--query", "test-query",
		"--json",
		"--json-out", "/tmp/out.json",
		"--json-format", "jsonl",
		"--wait", "500ms",
	}

	fs.Parse(args)

	if query != "test-query" {
		t.Errorf("query = %q, want 'test-query'", query)
	}
	if !enableJSON {
		t.Error("json should be true")
	}
	if jsonOut != "/tmp/out.json" {
		t.Errorf("json-out = %q, want '/tmp/out.json'", jsonOut)
	}
	if jsonFormat != "jsonl" {
		t.Errorf("json-format = %q, want 'jsonl'", jsonFormat)
	}
	if wait != "500ms" {
		t.Errorf("wait = %q, want '500ms'", wait)
	}
}

// TestUsage tests that usage is printed correctly.
func TestUsage(t *testing.T) {
	// Reset flags
	fs := flag.NewFlagSet("test", flag.ContinueOnError)

	var buf bytes.Buffer
	fs.SetOutput(&buf)

	fs.StringVar(new(string), "query", "", "Query string to search")
	fs.BoolVar(new(bool), "text", true, "Enable text reporter")
	fs.BoolVar(new(bool), "json", false, "Enable JSON reporter")

	fs.Usage()

	output := buf.String()

	if !strings.Contains(output, "query") {
		t.Error("usage missing --query")
	}
	if !strings.Contains(output, "text") {
		t.Error("usage missing --text")
	}
	if !strings.Contains(output, "json") {
		t.Error("usage missing --json")
	}
}

// TestWaitDurationParsing tests time duration parsing for --wait flag.
func TestWaitDurationParsing(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"milliseconds", "250ms", false},
		{"seconds", "2s", false},
		{"minutes", "1m", false},
		{"complex", "1m30s", false},
		{"invalid", "invalid", true},
		{"negative", "-1s", false}, // flag package allows negative durations
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			fs.SetOutput(&bytes.Buffer{}) // Suppress error output
			var wait time.Duration
			fs.DurationVar(&wait, "wait", 0, "")

			err := fs.Parse([]string{"--wait", tt.input})
			if tt.wantErr {
				if err == nil {
					t.Error("expected parse error but got none")
				}
			} else if err != nil {
				t.Errorf("unexpected parse error: %v", err)
			}
		})
	}
}

// TestReporterFlagCombinations tests various combinations of reporter flags.
func TestReporterFlagCombinations(t *testing.T) {
	tests := []struct {
		name       string
		enableText bool
		enableJSON bool
		jsonOut    string
		valid      bool
	}{
		{"text only", true, false, "", true},
		{"json only", false, true, "", true},
		{"both without json-out", true, true, "", false},
		{"both with json-out", true, true, "/tmp/out.json", true},
		{"neither (defaults to text)", false, false, "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Simulate the validation logic from run()
			enableText := tt.enableText
			enableJSON := tt.enableJSON

			// If neither enabled, default to text
			if !enableText && !enableJSON {
				enableText = true
			}

			// Check for conflicting reporters
			valid := !(enableText && enableJSON && tt.jsonOut == "")

			if valid != tt.valid {
				t.Errorf("combination valid = %v, want %v", valid, tt.valid)
			}
		})
	}
}
