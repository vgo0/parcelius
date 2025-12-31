package postman

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"testing"
)

// TestFlexibleStringUnmarshalJSON tests the flexibleString custom JSON unmarshaler.
func TestFlexibleStringUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:    "string value",
			input:   `"hello"`,
			want:    "hello",
			wantErr: false,
		},
		{
			name:    "empty string",
			input:   `""`,
			want:    "",
			wantErr: false,
		},
		{
			name:    "integer value",
			input:   `12345`,
			want:    "12345",
			wantErr: false,
		},
		{
			name:    "float value",
			input:   `123.456`,
			want:    "123.456",
			wantErr: false,
		},
		{
			name:    "negative integer",
			input:   `-42`,
			want:    "-42",
			wantErr: false,
		},
		{
			name:    "large integer",
			input:   `9999999999`,
			want:    "9999999999",
			wantErr: false,
		},
		{
			name:    "zero",
			input:   `0`,
			want:    "0",
			wantErr: false,
		},
		{
			name:    "scientific notation",
			input:   `1.5e10`,
			want:    "15000000000",
			wantErr: false,
		},
		{
			name:    "null value returns empty",
			input:   `null`,
			want:    "",
			wantErr: false,
		},
		{
			name:    "object value",
			input:   `{"key": "value"}`,
			wantErr: true,
		},
		{
			name:    "array value",
			input:   `[1, 2, 3]`,
			wantErr: true,
		},
		{
			name:    "boolean value",
			input:   `true`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fs flexibleString
			err := json.Unmarshal([]byte(tt.input), &fs)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none, result: %q", fs)
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if string(fs) != tt.want {
				t.Errorf("got %q, want %q", fs, tt.want)
			}
		})
	}
}

// TestFlexibleStringStringer tests the String() method.
func TestFlexibleStringStringer(t *testing.T) {
	fs := flexibleString("test-value")
	if got := fs.String(); got != "test-value" {
		t.Errorf("String() = %q, want %q", got, "test-value")
	}
}

// TestFlexibleParamsUnmarshalJSON tests the flexibleParams custom JSON unmarshaler.
func TestFlexibleParamsUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantLen   int
		wantFirst *requestParam
		wantErr   bool
	}{
		{
			name:      "array of param objects",
			input:     `[{"key": "foo", "value": "bar"}, {"key": "baz", "value": "qux"}]`,
			wantLen:   2,
			wantFirst: &requestParam{Key: "foo", Value: "bar"},
			wantErr:   false,
		},
		{
			name:      "empty array",
			input:     `[]`,
			wantLen:   0,
			wantFirst: nil,
			wantErr:   false,
		},
		{
			name:      "array of strings (discarded)",
			input:     `["", "some-string"]`,
			wantLen:   0, // strings are discarded
			wantFirst: nil,
			wantErr:   false,
		},
		{
			name:      "null value",
			input:     `null`,
			wantLen:   0,
			wantFirst: nil,
			wantErr:   false,
		},
		{
			name:      "single empty string array",
			input:     `[""]`,
			wantLen:   0,
			wantFirst: nil,
			wantErr:   false,
		},
		{
			name:    "invalid json",
			input:   `not-json`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fp flexibleParams
			err := json.Unmarshal([]byte(tt.input), &fp)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if len(fp) != tt.wantLen {
				t.Errorf("got length %d, want %d", len(fp), tt.wantLen)
				return
			}

			if tt.wantFirst != nil && len(fp) > 0 {
				if fp[0].Key != tt.wantFirst.Key || fp[0].Value != tt.wantFirst.Value {
					t.Errorf("first param = {%q, %q}, want {%q, %q}",
						fp[0].Key, fp[0].Value, tt.wantFirst.Key, tt.wantFirst.Value)
				}
			}
		})
	}
}

// TestFlexibleNestedParamsUnmarshalJSON tests the flexibleNestedParams custom JSON unmarshaler.
func TestFlexibleNestedParamsUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantLen   int
		wantFirst *nestedParam
		wantErr   bool
	}{
		{
			name:      "array of nested param objects",
			input:     `[{"key": "foo", "value": "bar", "type": "text"}, {"key": "baz", "value": "qux", "type": "secret"}]`,
			wantLen:   2,
			wantFirst: &nestedParam{Key: "foo", Value: "bar", Type: "text"},
			wantErr:   false,
		},
		{
			name:      "empty array",
			input:     `[]`,
			wantLen:   0,
			wantFirst: nil,
			wantErr:   false,
		},
		{
			name:      "array of strings (discarded)",
			input:     `["", "ignored"]`,
			wantLen:   0,
			wantFirst: nil,
			wantErr:   false,
		},
		{
			name:      "null value",
			input:     `null`,
			wantLen:   0,
			wantFirst: nil,
			wantErr:   false,
		},
		{
			name:    "invalid json",
			input:   `{invalid}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fp flexibleNestedParams
			err := json.Unmarshal([]byte(tt.input), &fp)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if len(fp) != tt.wantLen {
				t.Errorf("got length %d, want %d", len(fp), tt.wantLen)
				return
			}

			if tt.wantFirst != nil && len(fp) > 0 {
				if fp[0].Key != tt.wantFirst.Key || fp[0].Value != tt.wantFirst.Value || fp[0].Type != tt.wantFirst.Type {
					t.Errorf("first param = {%q, %q, %q}, want {%q, %q, %q}",
						fp[0].Key, fp[0].Value, fp[0].Type,
						tt.wantFirst.Key, tt.wantFirst.Value, tt.wantFirst.Type)
				}
			}
		})
	}
}

// TestParseRetryAfter tests the parseRetryAfter function.
func TestParseRetryAfter(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		wantPositive bool // whether we expect a positive duration (can't predict exact value due to time.Until)
		wantZero     bool // whether we expect zero (parsing failed)
	}{
		{
			name:         "valid timestamp in future",
			body:         `{"type":"error","title":"Too Many Requests","status":429,"detail":"Rate Limit exceeded. Retry after 9999999999."}`,
			wantPositive: true,
		},
		{
			name:     "timestamp in past returns 1 second",
			body:     `{"detail":"Rate Limit exceeded. Retry after 1000000000."}`,
			wantZero: false, // returns 1 second for past timestamps
		},
		{
			name:     "no retry after in body",
			body:     `{"error": "rate limited"}`,
			wantZero: true,
		},
		{
			name:     "empty body",
			body:     ``,
			wantZero: true,
		},
		{
			name:     "retry after with no number",
			body:     `Retry after .`,
			wantZero: true,
		},
		{
			name:         "retry after with valid number",
			body:         `Retry after 9999999999`,
			wantPositive: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseRetryAfter(tt.body)

			if tt.wantZero && got != 0 {
				t.Errorf("expected zero duration, got %v", got)
			}
			if tt.wantPositive && got <= 0 {
				t.Errorf("expected positive duration, got %v", got)
			}
		})
	}
}

// TestFindingDeduper tests the finding deduplication logic.
func TestFindingDeduper(t *testing.T) {
	deduper := newFindingDeduper()

	f1 := Finding{
		Collection: "test-collection",
		Request:    "test-request",
		URL:        "https://api.example.com",
		Location:   "header",
		Parameter:  "Authorization",
		Value:      "Bearer token123",
		Reason:     "header",
	}

	// First add should succeed
	if !deduper.Add(f1) {
		t.Error("first Add() should return true")
	}

	// Duplicate add should fail
	if deduper.Add(f1) {
		t.Error("duplicate Add() should return false")
	}

	// Different finding should succeed
	f2 := Finding{
		Collection: "test-collection",
		Request:    "test-request",
		URL:        "https://api.example.com",
		Location:   "body",
		Parameter:  "api_key",
		Value:      "secret123",
		Reason:     "body",
	}
	if !deduper.Add(f2) {
		t.Error("different finding Add() should return true")
	}

	// Same values but different field should succeed
	f3 := f1
	f3.Location = "query"
	if !deduper.Add(f3) {
		t.Error("finding with different location should return true")
	}
}

// TestFindingDeduperNilMap tests deduper handles nil map gracefully.
func TestFindingDeduperNilMap(t *testing.T) {
	deduper := &findingDeduper{seen: nil}
	f := Finding{Parameter: "test", Value: "value"}

	// Should not panic and should succeed
	if !deduper.Add(f) {
		t.Error("Add() with nil map should initialize and return true")
	}
}

// TestPassesFilters tests the filter logic.
func TestPassesFilters(t *testing.T) {
	tests := []struct {
		name         string
		paramPattern string
		valuePattern string
		finding      Finding
		want         bool
	}{
		{
			name:         "no filters passes all",
			paramPattern: "",
			valuePattern: "",
			finding:      Finding{Parameter: "anything", Value: "anything"},
			want:         true,
		},
		{
			name:         "param filter matches",
			paramPattern: "(?i)auth|token|key",
			valuePattern: "",
			finding:      Finding{Parameter: "Authorization", Value: "some-value"},
			want:         true,
		},
		{
			name:         "param filter does not match",
			paramPattern: "(?i)auth|token|key",
			valuePattern: "",
			finding:      Finding{Parameter: "Content-Type", Value: "application/json"},
			want:         false,
		},
		{
			name:         "value filter matches",
			paramPattern: "",
			valuePattern: "(?i)bearer|secret",
			finding:      Finding{Parameter: "header", Value: "Bearer xyz"},
			want:         true,
		},
		{
			name:         "value filter does not match",
			paramPattern: "",
			valuePattern: "(?i)bearer|secret",
			finding:      Finding{Parameter: "header", Value: "Basic credentials"},
			want:         false,
		},
		{
			name:         "both filters match",
			paramPattern: "(?i)auth",
			valuePattern: "(?i)bearer",
			finding:      Finding{Parameter: "Authorization", Value: "Bearer token"},
			want:         true,
		},
		{
			name:         "param matches but value does not",
			paramPattern: "(?i)auth",
			valuePattern: "(?i)bearer",
			finding:      Finding{Parameter: "Authorization", Value: "Basic token"},
			want:         false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var paramRegex, valueRegex *regexp.Regexp
			if tt.paramPattern != "" {
				paramRegex = regexp.MustCompile(tt.paramPattern)
			}
			if tt.valuePattern != "" {
				valueRegex = regexp.MustCompile(tt.valuePattern)
			}

			s := &Service{
				paramFilter: paramRegex,
				valueFilter: valueRegex,
			}

			if got := s.passesFilters(tt.finding); got != tt.want {
				t.Errorf("passesFilters() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestStringifyValue tests the stringifyValue helper function.
func TestStringifyValue(t *testing.T) {
	tests := []struct {
		name  string
		input any
		want  string
	}{
		{
			name:  "string value",
			input: "hello",
			want:  "hello",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "integer",
			input: 42,
			want:  "42",
		},
		{
			name:  "float",
			input: 3.14,
			want:  "3.14",
		},
		{
			name:  "boolean true",
			input: true,
			want:  "true",
		},
		{
			name:  "boolean false",
			input: false,
			want:  "false",
		},
		{
			name:  "nil",
			input: nil,
			want:  "null",
		},
		{
			name:  "map",
			input: map[string]any{"key": "value"},
			want:  `{"key":"value"}`,
		},
		{
			name:  "slice",
			input: []any{1, 2, 3},
			want:  "[1,2,3]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stringifyValue(tt.input); got != tt.want {
				t.Errorf("stringifyValue() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestCollectSensitiveValues tests the collectSensitiveValues method.
func TestCollectSensitiveValues(t *testing.T) {
	s := &Service{}

	tests := []struct {
		name     string
		input    any
		wantKeys []string
	}{
		{
			name:     "flat map",
			input:    map[string]any{"api_key": "secret123", "user": "test"},
			wantKeys: []string{"api_key", "user"},
		},
		{
			name:     "nested map (only top level keys)",
			input:    map[string]any{"outer": map[string]any{"inner": "value"}},
			wantKeys: []string{"outer"},
		},
		{
			name: "array of maps",
			input: []any{
				map[string]any{"key1": "val1"},
				map[string]any{"key2": "val2"},
			},
			wantKeys: []string{"key1", "key2"},
		},
		{
			name:     "primitive value (no callback)",
			input:    "just a string",
			wantKeys: []string{},
		},
		{
			name:     "empty map",
			input:    map[string]any{},
			wantKeys: []string{},
		},
		{
			name:     "empty array",
			input:    []any{},
			wantKeys: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var collected []string
			s.collectSensitiveValues(tt.input, func(key, value string) {
				collected = append(collected, key)
			})

			if len(collected) != len(tt.wantKeys) {
				t.Errorf("collected %d keys, want %d", len(collected), len(tt.wantKeys))
				return
			}

			// Create a set for easier comparison
			collectedSet := make(map[string]bool)
			for _, k := range collected {
				collectedSet[k] = true
			}
			for _, wantKey := range tt.wantKeys {
				if !collectedSet[wantKey] {
					t.Errorf("missing expected key %q", wantKey)
				}
			}
		})
	}
}

// TestSortOptionName tests the sortOptionName helper function.
func TestSortOptionName(t *testing.T) {
	tests := []struct {
		name    string
		sortOpt []searchSort
		want    string
	}{
		{
			name:    "nil sort option",
			sortOpt: nil,
			want:    "default (no sort)",
		},
		{
			name:    "views descending",
			sortOpt: []searchSort{{Field: "views", Order: "desc"}},
			want:    "views desc",
		},
		{
			name:    "updatedAt ascending",
			sortOpt: []searchSort{{Field: "updatedAt", Order: "asc"}},
			want:    "updatedAt asc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sortOptionName(tt.sortOpt); got != tt.want {
				t.Errorf("sortOptionName() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestTruncateBody tests the truncateBody helper function.
func TestTruncateBody(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		maxLen int
		want   string
	}{
		{
			name:   "short body not truncated",
			body:   "hello",
			maxLen: 10,
			want:   "hello",
		},
		{
			name:   "exact length not truncated",
			body:   "hello",
			maxLen: 5,
			want:   "hello",
		},
		{
			name:   "long body truncated",
			body:   "hello world this is a long message",
			maxLen: 10,
			want:   "hello worl...[truncated]",
		},
		{
			name:   "body with whitespace trimmed",
			body:   "  hello  ",
			maxLen: 10,
			want:   "hello",
		},
		{
			name:   "empty body",
			body:   "",
			maxLen: 10,
			want:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truncateBody(tt.body, tt.maxLen); got != tt.want {
				t.Errorf("truncateBody() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestNewService tests the Service constructor.
func TestNewService(t *testing.T) {
	mockClient := &mockHTTPDoer{}
	opts := ServiceOptions{
		WaitBetweenRequests: 100,
		ParamPattern:        regexp.MustCompile("test"),
		ValuePattern:        regexp.MustCompile("value"),
		PrintURL:            true,
	}

	svc := NewService(mockClient, "https://api.example.com", opts)

	if svc == nil {
		t.Fatal("NewService returned nil")
	}
	if svc.baseURL != "https://api.example.com" {
		t.Errorf("baseURL = %q, want %q", svc.baseURL, "https://api.example.com")
	}
	if svc.wait != 100 {
		t.Errorf("wait = %v, want %v", svc.wait, 100)
	}
	if !svc.printURL {
		t.Error("printURL should be true")
	}
	if svc.seenRequests == nil {
		t.Error("seenRequests map should be initialized")
	}
	if svc.workspaceMap == nil {
		t.Error("workspaceMap should be initialized")
	}
	if svc.teamMap == nil {
		t.Error("teamMap should be initialized")
	}
	if svc.requestMap == nil {
		t.Error("requestMap should be initialized")
	}
	if svc.collectionMap == nil {
		t.Error("collectionMap should be initialized")
	}
}

// mockHTTPDoer is a simple mock for testing.
type mockHTTPDoer struct{}

func (m *mockHTTPDoer) NewRequest(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	return http.NewRequestWithContext(ctx, method, url, body)
}

func (m *mockHTTPDoer) Do(req *http.Request) (*http.Response, error) {
	return nil, nil
}
