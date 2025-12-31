package postman

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/vgo0/parcelius/internal/httpclient"
)

const (
	CollectionEndpoint   = "https://www.postman.com/_api/collection/"
	FolderEndpoint       = "https://www.postman.com/_api/folder/"
	RequestEndpoint      = "https://www.postman.com/_api/request/"
	ResponseEndpoint     = "https://www.postman.com/_api/response/?request="
	OriginURL            = "https://www.postman.com"
	DefaultRateLimitWait = 30 * time.Second // fallback wait time for 429 without timestamp
)

// StatusReporter receives formatted status updates for long-running stages.
type StatusReporter interface {
	Updatef(format string, args ...any)
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
}

// Service manages communication with the Postman proxy API.
type Service struct {
	client        httpclient.HTTPDoer
	baseURL       string
	wait          time.Duration
	paramFilter   *regexp.Regexp
	valueFilter   *regexp.Regexp
	printURL      bool
	seenRequests  map[string]struct{} // tracks request IDs already scanned
	workspaceMap  map[string]WorkspaceRef
	teamMap       map[string]TeamRef
	requestMap    map[string]RequestRef
	collectionMap map[string]CollectionRef
}

// ServiceOptions tune throttling and filtering behavior.
type ServiceOptions struct {
	WaitBetweenRequests time.Duration
	ParamPattern        *regexp.Regexp
	ValuePattern        *regexp.Regexp
	PrintURL            bool
}

// NewService constructs a Service with shared HTTP primitives.
func NewService(client httpclient.HTTPDoer, baseURL string, opts ServiceOptions) *Service {
	return &Service{
		client:        client,
		baseURL:       baseURL,
		wait:          opts.WaitBetweenRequests,
		paramFilter:   opts.ParamPattern,
		valueFilter:   opts.ValuePattern,
		printURL:      opts.PrintURL,
		seenRequests:  make(map[string]struct{}),
		workspaceMap:  make(map[string]WorkspaceRef),
		teamMap:       make(map[string]TeamRef),
		requestMap:    make(map[string]RequestRef),
		collectionMap: make(map[string]CollectionRef),
	}
}

// Result captures a high-level summary of a search run.
type Result struct {
	Workspaces   []WorkspaceRef
	Teams        []TeamRef
	Collections  []CollectionRef
	Environments int
	Requests     int
	Findings     []Finding
}

// Finding represents a potentially interesting parameter/value pair.
type Finding struct {
	Collection string
	Request    string
	URL        string
	Location   string
	Parameter  string
	Value      string
	Reason     string
}

// WorkspaceRef stores identifiers used during discovery.
type WorkspaceRef struct {
	URL       string
	Publisher string
	Slug      string
}

// TeamRef stores the public handle for bookkeeping/reporting.
type TeamRef struct {
	URL    string
	Handle string
}

// CollectionRef links a workspace URL with the remote collection identifier.
type CollectionRef struct {
	ID           string
	WorkspaceURL string
}

// RequestRef stores request identifiers from direct search.
type RequestRef struct {
	ID             string
	OwnerID        string
	Name           string
	Method         string
	URL            string
	CollectionID   string
	CollectionName string
	WorkspaceName  string
}

// ReconResult bundles the reconnaissance phase output.
type ReconResult struct {
	Workspaces  []WorkspaceRef
	Teams       []TeamRef
	Requests    []RequestRef
	Collections []CollectionRef
}

// DiscoveryResult bundles workspace element enumeration.
type DiscoveryResult struct {
	Collections  []CollectionRef
	Environments int
}

// ScanResult bundles request-level analysis findings.
type ScanResult struct {
	Requests int
	Findings []Finding
}

func (s *Service) proxyRequest(ctx context.Context, payload any, reporter StatusReporter) (*http.Response, error) {
	s.throttle()
	buf := bytes.Buffer{}
	if err := json.NewEncoder(&buf).Encode(payload); err != nil {
		return nil, err
	}

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			// Wait before retry (exponential backoff)
			time.Sleep(time.Duration(attempt) * time.Second)
		}

		// Re-encode for each attempt since buffer was consumed
		buf.Reset()
		if err := json.NewEncoder(&buf).Encode(payload); err != nil {
			return nil, err
		}

		req, err := s.client.NewRequest(ctx, http.MethodPost, s.baseURL, &buf)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Origin", OriginURL)
		req.Header.Set("Referer", OriginURL+"/")
		resp, err := s.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode >= http.StatusBadRequest {
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			bodyStr := strings.TrimSpace(string(body))
			lastErr = fmt.Errorf("postman proxy %s: %s", resp.Status, bodyStr)

			// Handle 429 Too Many Requests with retry-after timestamp
			if resp.StatusCode == http.StatusTooManyRequests {
				waitDuration := parseRetryAfter(bodyStr)
				if waitDuration <= 0 {
					waitDuration = DefaultRateLimitWait // fallback if no timestamp
				}
				infof(reporter, "rate limited - waiting %s before retry...", waitDuration.Round(time.Second))
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(waitDuration):
				}
				// Reset attempt counter to give a fresh retry after waiting
				attempt = 0
				continue
			}

			// Retry on server errors (5xx) but not client errors (4xx)
			if resp.StatusCode < 500 {
				return nil, lastErr
			}
			continue
		}
		return resp, nil
	}
	return nil, fmt.Errorf("failed after 3 attempts: %w", lastErr)
}

// parseRetryAfter extracts the retry timestamp from a 429 response body
// and returns the duration to wait. Returns 0 if parsing fails.
func parseRetryAfter(body string) time.Duration {
	// Look for "Retry after <timestamp>" pattern in the response
	// Example: {"type":"...","title":"Too Many Requests","status":429,"detail":"Rate Limit exceeded. Retry after 1767058373."}
	idx := strings.Index(body, "Retry after ")
	if idx == -1 {
		return 0
	}

	// Extract the timestamp part
	timestampStr := body[idx+len("Retry after "):]
	// Find end of number (period, quote, or end of string)
	endIdx := 0
	for endIdx < len(timestampStr) && (timestampStr[endIdx] >= '0' && timestampStr[endIdx] <= '9') {
		endIdx++
	}
	if endIdx == 0 {
		return 0
	}

	timestamp, err := strconv.ParseInt(timestampStr[:endIdx], 10, 64)
	if err != nil {
		return 0
	}

	retryTime := time.Unix(timestamp, 0)
	waitDuration := time.Until(retryTime)

	// Add a small buffer and ensure we don't wait negative time
	if waitDuration < 0 {
		return time.Second
	}
	return waitDuration + time.Second // Add 1 second buffer
}

func (s *Service) getJSON(ctx context.Context, url string, referer string, target any, reporter StatusReporter) error {
	s.throttle()

	if s.printURL {
		infof(reporter, "GET %s", url)
	}

	var lastErr error
	rateLimitRetries := 0
	const maxRateLimitRetries = 3
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			// Wait before retry (exponential backoff)
			time.Sleep(time.Duration(attempt) * time.Second)
		}

		req, err := s.client.NewRequest(ctx, http.MethodGet, url, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Origin", OriginURL)
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		resp, err := s.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()
		if resp.StatusCode >= http.StatusBadRequest {
			body, _ := io.ReadAll(resp.Body)
			bodyStr := strings.TrimSpace(string(body))
			lastErr = fmt.Errorf("GET %s: %s - %s", url, resp.Status, bodyStr)

			// Handle 429 Too Many Requests with retry-after timestamp
			if resp.StatusCode == http.StatusTooManyRequests {
				rateLimitRetries++
				if rateLimitRetries > maxRateLimitRetries {
					return fmt.Errorf("rate limited %d times, skipping: %w", rateLimitRetries, lastErr)
				}
				waitDuration := parseRetryAfter(bodyStr)
				if waitDuration <= 0 {
					waitDuration = DefaultRateLimitWait // fallback if no timestamp
				}
				infof(reporter, "rate limited (%d/%d) - waiting %s before retry...", rateLimitRetries, maxRateLimitRetries, waitDuration.Round(time.Second))
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(waitDuration):
				}
				// Reset attempt counter to give a fresh retry after waiting
				attempt = 0
				continue
			}

			// Retry on server errors (5xx) but not client errors (4xx)
			if resp.StatusCode < 500 {
				return lastErr
			}
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		err = json.Unmarshal(body, target)
		if err != nil {
			// Include response details for JSON decode errors
			lastErr = fmt.Errorf("GET %s: status %d - decode error: %w - response: %s", url, resp.StatusCode, err, truncateBody(string(body), 500))
			continue
		}
		return nil
	}
	return fmt.Errorf("failed after 3 attempts: %w", lastErr)
}

func decodeResponse[T any](resp *http.Response, target *T) error {
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(target)
}

func reportf(cb StatusReporter, format string, args ...any) {
	if cb != nil {
		cb.Updatef(format, args...)
	}
}

func infof(cb StatusReporter, format string, args ...any) {
	if cb != nil {
		cb.Infof(format, args...)
	}
}

func warnf(cb StatusReporter, format string, args ...any) {
	if cb != nil {
		cb.Warnf(format, args...)
	}
}

func (s *Service) throttle() {
	if s.wait <= 0 {
		return
	}
	time.Sleep(s.wait)
}

// truncateBody truncates the response body to maxLen characters for error logging
func truncateBody(body string, maxLen int) string {
	body = strings.TrimSpace(body)
	if len(body) <= maxLen {
		return body
	}
	return body[:maxLen] + "...[truncated]"
}

func (s *Service) passesFilters(f Finding) bool {
	if s.paramFilter != nil && !s.paramFilter.MatchString(f.Parameter) {
		return false
	}
	if s.valueFilter != nil && !s.valueFilter.MatchString(f.Value) {
		return false
	}
	return true
}
