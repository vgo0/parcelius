package report

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestNewManagerValidation tests constructor validation.
func TestNewManagerValidation(t *testing.T) {
	tests := []struct {
		name    string
		opts    Options
		wantErr bool
	}{
		{
			name: "text enabled",
			opts: Options{
				EnableText: true,
				EnableJSON: false,
			},
			wantErr: false,
		},
		{
			name: "json enabled",
			opts: Options{
				EnableText: false,
				EnableJSON: true,
			},
			wantErr: false,
		},
		{
			name: "both enabled with json-out",
			opts: Options{
				EnableText:   true,
				EnableJSON:   true,
				JSONFilePath: "TEMP",
			},
			wantErr: false,
		},
		{
			name: "neither enabled",
			opts: Options{
				EnableText: false,
				EnableJSON: false,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := tt.opts
			opts.Stdout = &bytes.Buffer{}

			// Use temp file for JSON output to avoid leftover files
			if opts.JSONFilePath == "TEMP" {
				opts.JSONFilePath = filepath.Join(t.TempDir(), "test.json")
			}

			mgr, err := NewManager(opts)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if mgr == nil {
				t.Error("manager is nil")
			}

			mgr.Close(context.Background())
		})
	}
}

// TestGroupFindings tests the finding grouping logic.
func TestGroupFindings(t *testing.T) {
	findings := []Finding{
		{Collection: "col1", Request: "req1", URL: "http://a.com", Location: "header", Parameter: "Auth", Value: "token1"},
		{Collection: "col1", Request: "req1", URL: "http://a.com", Location: "body", Parameter: "key", Value: "secret"},
		{Collection: "col1", Request: "req2", URL: "http://b.com", Location: "header", Parameter: "X-Key", Value: "api-key"},
		{Collection: "col2", Request: "req3", URL: "http://c.com", Location: "query", Parameter: "token", Value: "abc"},
	}

	grouped := GroupFindings(findings)

	if len(grouped) != 3 {
		t.Errorf("got %d groups, want 3", len(grouped))
	}

	// First group should have 2 findings (same collection+request+url)
	if len(grouped[0].Findings) != 2 {
		t.Errorf("first group has %d findings, want 2", len(grouped[0].Findings))
	}

	// Verify grouping keys
	if grouped[0].Collection != "col1" || grouped[0].Request != "req1" {
		t.Errorf("first group = {%s, %s}, want {col1, req1}", grouped[0].Collection, grouped[0].Request)
	}
}

// TestGroupFindingsEmpty tests grouping with no findings.
func TestGroupFindingsEmpty(t *testing.T) {
	grouped := GroupFindings([]Finding{})

	if len(grouped) != 0 {
		t.Errorf("got %d groups, want 0", len(grouped))
	}
}

// TestGroupFindingsOrder tests that grouping preserves insertion order.
func TestGroupFindingsOrder(t *testing.T) {
	findings := []Finding{
		{Collection: "col1", Request: "req1", URL: "http://a.com"},
		{Collection: "col2", Request: "req2", URL: "http://b.com"},
		{Collection: "col3", Request: "req3", URL: "http://c.com"},
	}

	grouped := GroupFindings(findings)

	if len(grouped) != 3 {
		t.Fatalf("got %d groups, want 3", len(grouped))
	}

	// Verify order is preserved
	if grouped[0].Collection != "col1" {
		t.Errorf("first group collection = %q, want %q", grouped[0].Collection, "col1")
	}
	if grouped[1].Collection != "col2" {
		t.Errorf("second group collection = %q, want %q", grouped[1].Collection, "col2")
	}
	if grouped[2].Collection != "col3" {
		t.Errorf("third group collection = %q, want %q", grouped[2].Collection, "col3")
	}
}

// TestWriteSummaryText tests text format summary output.
func TestWriteSummaryText(t *testing.T) {
	var buf bytes.Buffer
	mgr, err := NewManager(Options{
		EnableText: true,
		Stdout:     &buf,
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	defer mgr.Close(context.Background())

	stats := RunStats{
		Query:                  "test-query",
		StartedAt:              time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
		CompletedAt:            time.Date(2024, 1, 15, 10, 35, 0, 0, time.UTC),
		WorkspacesDiscovered:   5,
		TeamsDiscovered:        3,
		CollectionsScanned:     10,
		EnvironmentsDiscovered: 2,
		RequestsAnalyzed:       100,
		FindingsCount:          25,
		Notes:                  "Test notes",
	}

	if err := mgr.WriteSummary(context.Background(), stats); err != nil {
		t.Fatalf("WriteSummary() error = %v", err)
	}

	output := buf.String()

	// Check key information is present
	checks := []string{
		"Query: test-query",
		"Workspaces: 5",
		"Teams: 3",
		"Collections scanned: 10",
		"Environments: 2",
		"Requests: 100",
		"Findings: 25",
		"Notes: Test notes",
	}

	for _, check := range checks {
		if !strings.Contains(output, check) {
			t.Errorf("output missing %q", check)
		}
	}
}

// TestWriteSummaryJSON tests JSON format summary output.
func TestWriteSummaryJSON(t *testing.T) {
	var buf bytes.Buffer
	mgr, err := NewManager(Options{
		EnableJSON: true,
		JSONFormat: "json",
		Stdout:     &buf,
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}

	stats := RunStats{
		Query:         "test-query",
		FindingsCount: 10,
	}

	if err := mgr.WriteSummary(context.Background(), stats); err != nil {
		t.Fatalf("WriteSummary() error = %v", err)
	}

	// Close to flush JSON
	if err := mgr.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Parse the output
	var report FullReport
	if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
		t.Fatalf("failed to parse JSON output: %v\nOutput: %s", err, buf.String())
	}

	if report.Summary == nil {
		t.Error("summary is nil")
	} else {
		if report.Summary.Query != "test-query" {
			t.Errorf("query = %q, want %q", report.Summary.Query, "test-query")
		}
		if report.Summary.FindingsCount != 10 {
			t.Errorf("findings count = %d, want %d", report.Summary.FindingsCount, 10)
		}
	}
}

// TestWriteSummaryJSONL tests JSONL format summary output.
func TestWriteSummaryJSONL(t *testing.T) {
	var buf bytes.Buffer
	mgr, err := NewManager(Options{
		EnableJSON: true,
		JSONFormat: "jsonl",
		Stdout:     &buf,
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	defer mgr.Close(context.Background())

	stats := RunStats{
		Query:         "test-query",
		FindingsCount: 5,
	}

	if err := mgr.WriteSummary(context.Background(), stats); err != nil {
		t.Fatalf("WriteSummary() error = %v", err)
	}

	// Parse each line
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1", len(lines))
	}

	var payload struct {
		Type string   `json:"type"`
		Data RunStats `json:"data"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &payload); err != nil {
		t.Fatalf("failed to parse JSONL: %v", err)
	}

	if payload.Type != "summary" {
		t.Errorf("type = %q, want %q", payload.Type, "summary")
	}
	if payload.Data.Query != "test-query" {
		t.Errorf("query = %q, want %q", payload.Data.Query, "test-query")
	}
}

// TestWriteGroupedFindingsText tests text format findings output.
func TestWriteGroupedFindingsText(t *testing.T) {
	var buf bytes.Buffer
	mgr, err := NewManager(Options{
		EnableText: true,
		Stdout:     &buf,
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	defer mgr.Close(context.Background())

	findings := []Finding{
		{Collection: "TestCol", Request: "TestReq", URL: "http://test.com", Location: "header", Parameter: "Auth", Value: "secret", Reason: "header"},
		{Collection: "TestCol", Request: "TestReq", URL: "http://test.com", Location: "body", Parameter: "key", Value: "value", Reason: "body"},
	}

	if err := mgr.WriteGroupedFindings(context.Background(), findings); err != nil {
		t.Fatalf("WriteGroupedFindings() error = %v", err)
	}

	output := buf.String()

	// Check output contains expected parts
	if !strings.Contains(output, "[finding]") {
		t.Error("output missing [finding] marker")
	}
	if !strings.Contains(output, "TestCol") {
		t.Error("output missing collection name")
	}
	if !strings.Contains(output, "http://test.com") {
		t.Error("output missing URL")
	}
	if !strings.Contains(output, "Auth = secret") {
		t.Error("output missing Auth finding")
	}
}

// TestWriteGroupedFindingsJSONL tests JSONL format findings output.
func TestWriteGroupedFindingsJSONL(t *testing.T) {
	var buf bytes.Buffer
	mgr, err := NewManager(Options{
		EnableJSON: true,
		JSONFormat: "jsonl",
		Stdout:     &buf,
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	defer mgr.Close(context.Background())

	findings := []Finding{
		{Collection: "col1", Request: "req1", URL: "http://a.com", Location: "header", Parameter: "Auth", Value: "token"},
		{Collection: "col2", Request: "req2", URL: "http://b.com", Location: "body", Parameter: "key", Value: "secret"},
	}

	if err := mgr.WriteGroupedFindings(context.Background(), findings); err != nil {
		t.Fatalf("WriteGroupedFindings() error = %v", err)
	}

	// Parse each line
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2", len(lines))
	}

	var payload struct {
		Type string         `json:"type"`
		Data GroupedFinding `json:"data"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &payload); err != nil {
		t.Fatalf("failed to parse JSONL: %v", err)
	}

	if payload.Type != "grouped_finding" {
		t.Errorf("type = %q, want %q", payload.Type, "grouped_finding")
	}
}

// TestWriteGroupedFindingsJSON tests JSON format findings output.
func TestWriteGroupedFindingsJSON(t *testing.T) {
	var buf bytes.Buffer
	mgr, err := NewManager(Options{
		EnableJSON: true,
		JSONFormat: "json",
		Stdout:     &buf,
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}

	findings := []Finding{
		{Collection: "col1", Request: "req1", URL: "http://a.com", Location: "header", Parameter: "Auth", Value: "token"},
	}

	stats := RunStats{Query: "test", FindingsCount: 1}
	mgr.WriteSummary(context.Background(), stats)
	mgr.WriteGroupedFindings(context.Background(), findings)

	// Close to flush JSON
	if err := mgr.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	var report FullReport
	if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
		t.Fatalf("failed to parse JSON: %v\nOutput: %s", err, buf.String())
	}

	if len(report.Findings) != 1 {
		t.Errorf("got %d finding groups, want 1", len(report.Findings))
	}
}

// TestFileOutput tests writing to files.
func TestFileOutput(t *testing.T) {
	tempDir := t.TempDir()
	textPath := filepath.Join(tempDir, "output.txt")
	jsonPath := filepath.Join(tempDir, "output.json")

	mgr, err := NewManager(Options{
		EnableText:   true,
		EnableJSON:   true,
		TextFilePath: textPath,
		JSONFilePath: jsonPath,
		JSONFormat:   "json",
		Stdout:       &bytes.Buffer{},
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}

	stats := RunStats{Query: "file-test", FindingsCount: 1}
	mgr.WriteSummary(context.Background(), stats)

	findings := []Finding{
		{Collection: "col", Request: "req", URL: "http://x.com", Location: "body", Parameter: "key", Value: "val"},
	}
	mgr.WriteGroupedFindings(context.Background(), findings)

	if err := mgr.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Verify text file
	textContent, err := os.ReadFile(textPath)
	if err != nil {
		t.Fatalf("failed to read text file: %v", err)
	}
	if !strings.Contains(string(textContent), "file-test") {
		t.Error("text file missing query")
	}

	// Verify JSON file
	jsonContent, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("failed to read JSON file: %v", err)
	}
	var report FullReport
	if err := json.Unmarshal(jsonContent, &report); err != nil {
		t.Fatalf("failed to parse JSON file: %v", err)
	}
	if report.Summary.Query != "file-test" {
		t.Errorf("JSON query = %q, want %q", report.Summary.Query, "file-test")
	}
}

// TestWriteFinding tests single finding output (for JSONL).
func TestWriteFinding(t *testing.T) {
	var buf bytes.Buffer
	mgr, err := NewManager(Options{
		EnableJSON: true,
		JSONFormat: "jsonl",
		Stdout:     &buf,
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	defer mgr.Close(context.Background())

	finding := Finding{
		Collection: "TestCollection",
		Request:    "TestRequest",
		URL:        "http://api.example.com",
		Location:   "header",
		Parameter:  "Authorization",
		Value:      "Bearer secret",
		Reason:     "header",
	}

	if err := mgr.WriteFinding(context.Background(), finding); err != nil {
		t.Fatalf("WriteFinding() error = %v", err)
	}

	var payload struct {
		Type string  `json:"type"`
		Data Finding `json:"data"`
	}
	if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	if payload.Type != "finding" {
		t.Errorf("type = %q, want %q", payload.Type, "finding")
	}
	if payload.Data.Parameter != "Authorization" {
		t.Errorf("parameter = %q, want %q", payload.Data.Parameter, "Authorization")
	}
}

// TestRunStatsJSON tests RunStats JSON serialization.
func TestRunStatsJSON(t *testing.T) {
	stats := RunStats{
		Query:                  "test-query",
		StartedAt:              time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC),
		CompletedAt:            time.Date(2024, 1, 15, 11, 0, 0, 0, time.UTC),
		WorkspacesDiscovered:   5,
		TeamsDiscovered:        3,
		CollectionsScanned:     10,
		EnvironmentsDiscovered: 2,
		RequestsAnalyzed:       100,
		FindingsCount:          25,
		Notes:                  "Some notes",
	}

	data, err := json.Marshal(stats)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var decoded RunStats
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if decoded.Query != stats.Query {
		t.Errorf("query = %q, want %q", decoded.Query, stats.Query)
	}
	if decoded.FindingsCount != stats.FindingsCount {
		t.Errorf("findings = %d, want %d", decoded.FindingsCount, stats.FindingsCount)
	}
}

// TestFindingJSON tests Finding JSON serialization.
func TestFindingJSON(t *testing.T) {
	finding := Finding{
		Collection: "col",
		Request:    "req",
		URL:        "http://test.com",
		Location:   "header",
		Parameter:  "X-API-Key",
		Value:      "secret-key",
		Reason:     "header",
	}

	data, err := json.Marshal(finding)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var decoded Finding
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if decoded.Parameter != finding.Parameter {
		t.Errorf("parameter = %q, want %q", decoded.Parameter, finding.Parameter)
	}
	if decoded.Value != finding.Value {
		t.Errorf("value = %q, want %q", decoded.Value, finding.Value)
	}
}

// TestDefaultJSONFormat tests that empty JSONFormat defaults to "json".
func TestDefaultJSONFormat(t *testing.T) {
	var buf bytes.Buffer
	mgr, err := NewManager(Options{
		EnableJSON: true,
		JSONFormat: "", // Empty - should default to "json"
		Stdout:     &buf,
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}

	// Verify it's using json format (buffered) not jsonl (streaming)
	stats := RunStats{Query: "test"}
	mgr.WriteSummary(context.Background(), stats)

	// Before close, buffer should be empty for json format
	if buf.Len() > 0 {
		t.Error("expected json format to buffer output, but got immediate output")
	}

	mgr.Close(context.Background())

	// After close, should have JSON
	if buf.Len() == 0 {
		t.Error("expected output after Close()")
	}
}

// TestInvalidFilePath tests error handling for invalid file paths.
func TestInvalidFilePath(t *testing.T) {
	// Try to create a file in a non-existent directory
	_, err := NewManager(Options{
		EnableText:   true,
		TextFilePath: "/nonexistent/path/to/file.txt",
		Stdout:       &bytes.Buffer{},
	})

	if err == nil {
		t.Error("expected error for invalid file path")
	}
}
