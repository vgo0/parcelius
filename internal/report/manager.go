package report

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Options configure the reporter composition.
type Options struct {
	EnableText   bool
	EnableJSON   bool
	TextFilePath string
	JSONFilePath string
	JSONFormat   string // "json" (default, single object) or "jsonl" (JSON Lines streaming)
	Stdout       io.Writer
}

// RunStats summarizes a full run.
type RunStats struct {
	Query                  string    `json:"query"`
	StartedAt              time.Time `json:"startedAt"`
	CompletedAt            time.Time `json:"completedAt"`
	WorkspacesDiscovered   int       `json:"workspacesDiscovered"`
	TeamsDiscovered        int       `json:"teamsDiscovered"`
	CollectionsScanned     int       `json:"collectionsScanned"`
	EnvironmentsDiscovered int       `json:"environmentsDiscovered"`
	RequestsAnalyzed       int       `json:"requestsAnalyzed"`
	FindingsCount          int       `json:"findingsCount"`
	Notes                  string    `json:"notes"`
}

// Finding represents a sensitive parameter/value match.
type Finding struct {
	Collection string `json:"collection"`
	Request    string `json:"request"`
	URL        string `json:"url"`
	Location   string `json:"location"`
	Parameter  string `json:"parameter"`
	Value      string `json:"value"`
	Reason     string `json:"reason"`
}

// GroupedFinding groups multiple findings under the same request.
type GroupedFinding struct {
	Collection string    `json:"collection"`
	Request    string    `json:"request"`
	URL        string    `json:"url"`
	Findings   []Finding `json:"findings"`
}

// FullReport represents the complete JSON output structure.
type FullReport struct {
	Summary  *RunStats        `json:"summary"`
	Findings []GroupedFinding `json:"findings"`
}

// Manager fans out structured messages to text and/or JSON sinks.
type Manager struct {
	opts        Options
	textWriter  io.Writer
	jsonWriter  io.Writer
	jsonEncoder *json.Encoder // used for JSONL streaming
	textCloser  io.Closer
	jsonCloser  io.Closer
	mu          sync.Mutex
	// Buffered data for JSON format
	bufferedSummary  *RunStats
	bufferedFindings []GroupedFinding
}

// NewManager builds the configured reporters.
func NewManager(opts Options) (*Manager, error) {
	if !opts.EnableText && !opts.EnableJSON {
		return nil, errors.New("at least one reporter must be enabled")
	}

	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}

	// Default to "json" format if not specified
	if opts.JSONFormat == "" {
		opts.JSONFormat = "json"
	}

	mgr := &Manager{opts: opts}

	if opts.EnableText {
		writer := opts.Stdout
		if opts.TextFilePath != "" {
			file, err := os.Create(opts.TextFilePath)
			if err != nil {
				return nil, err
			}
			mgr.textCloser = file
			writer = io.MultiWriter(opts.Stdout, file)
		}
		mgr.textWriter = writer
	}

	if opts.EnableJSON {
		writer := opts.Stdout
		if opts.EnableText {
			writer = io.Discard
		}
		if opts.JSONFilePath != "" {
			file, err := os.Create(opts.JSONFilePath)
			if err != nil {
				return nil, err
			}
			mgr.jsonCloser = file
			if opts.EnableText {
				writer = file
			} else {
				writer = io.MultiWriter(opts.Stdout, file)
			}
		}
		mgr.jsonWriter = writer

		// Only create encoder for JSONL streaming format
		if opts.JSONFormat == "jsonl" {
			encoder := json.NewEncoder(writer)
			encoder.SetEscapeHTML(false)
			mgr.jsonEncoder = encoder
		}
	}

	return mgr, nil
}

// Close flushes any open files.
func (m *Manager) Close(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var firstErr error

	// For JSON format, write the complete buffered report
	if m.opts.EnableJSON && m.opts.JSONFormat == "json" && m.jsonWriter != nil {
		report := FullReport{
			Summary:  m.bufferedSummary,
			Findings: m.bufferedFindings,
		}
		data, err := json.MarshalIndent(report, "", "    ")
		if err != nil {
			firstErr = err
		} else {
			if _, err := m.jsonWriter.Write(data); err != nil {
				firstErr = err
			}
			// Add trailing newline
			if _, err := m.jsonWriter.Write([]byte("\n")); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}

	if m.textCloser != nil {
		if err := m.textCloser.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if m.jsonCloser != nil {
		if err := m.jsonCloser.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// WriteSummary emits the summary to the configured writers.
func (m *Manager) WriteSummary(ctx context.Context, stats RunStats) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.opts.EnableText {
		fmt.Fprintf(m.textWriter, "Query: %s\n", stats.Query)
		fmt.Fprintf(m.textWriter, "Workspaces: %d | Teams: %d\n", stats.WorkspacesDiscovered, stats.TeamsDiscovered)
		fmt.Fprintf(m.textWriter, "Collections scanned: %d\n", stats.CollectionsScanned)
		fmt.Fprintf(m.textWriter, "Environments: %d | Requests: %d\n", stats.EnvironmentsDiscovered, stats.RequestsAnalyzed)
		fmt.Fprintf(m.textWriter, "Findings: %d\n", stats.FindingsCount)
		fmt.Fprintf(m.textWriter, "Started: %s\n", stats.StartedAt.Format(time.RFC3339))
		fmt.Fprintf(m.textWriter, "Finished: %s\n", stats.CompletedAt.Format(time.RFC3339))
		if stats.Notes != "" {
			fmt.Fprintf(m.textWriter, "Notes: %s\n", stats.Notes)
		}
		fmt.Fprintln(m.textWriter)
	}

	if m.opts.EnableJSON {
		if m.opts.JSONFormat == "jsonl" {
			// JSONL: stream immediately
			payload := struct {
				Type string   `json:"type"`
				Data RunStats `json:"data"`
			}{Type: "summary", Data: stats}
			if err := m.jsonEncoder.Encode(payload); err != nil {
				return err
			}
		} else {
			// JSON: buffer for later
			m.bufferedSummary = &stats
		}
	}

	return nil
}

// WriteFinding emits a single finding to the configured sinks.
func (m *Manager) WriteFinding(ctx context.Context, finding Finding) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.opts.EnableText {
		fmt.Fprintf(m.textWriter, "[finding] %s -> %s | %s | %s | %s = %s (%s)\n",
			finding.Collection,
			finding.Request,
			finding.URL,
			finding.Location,
			finding.Parameter,
			finding.Value,
			finding.Reason,
		)
	}

	if m.opts.EnableJSON {
		payload := struct {
			Type string  `json:"type"`
			Data Finding `json:"data"`
		}{Type: "finding", Data: finding}
		if err := m.jsonEncoder.Encode(payload); err != nil {
			return err
		}
	}

	return nil
}

// GroupFindings groups findings by Collection+Request+URL.
func GroupFindings(findings []Finding) []GroupedFinding {
	// Use a map to group findings by composite key
	groupMap := make(map[string]*GroupedFinding)
	var order []string // preserve insertion order

	for _, f := range findings {
		key := f.Collection + "|" + f.Request + "|" + f.URL
		if group, exists := groupMap[key]; exists {
			group.Findings = append(group.Findings, f)
		} else {
			groupMap[key] = &GroupedFinding{
				Collection: f.Collection,
				Request:    f.Request,
				URL:        f.URL,
				Findings:   []Finding{f},
			}
			order = append(order, key)
		}
	}

	// Build result slice in original order
	result := make([]GroupedFinding, 0, len(order))
	for _, key := range order {
		result = append(result, *groupMap[key])
	}
	return result
}

// WriteGroupedFindings emits all findings grouped by request.
func (m *Manager) WriteGroupedFindings(ctx context.Context, findings []Finding) error {
	grouped := GroupFindings(findings)

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, group := range grouped {
		if m.opts.EnableText {
			// Write header line
			fmt.Fprintf(m.textWriter, "\n[finding] %s -> %s\n", group.Collection, group.Request)
			fmt.Fprintf(m.textWriter, "          %s\n", group.URL)

			// Write each finding under the header
			for _, f := range group.Findings {
				fmt.Fprintf(m.textWriter, "          %s | %s = %s (%s)\n",
					f.Location,
					f.Parameter,
					f.Value,
					f.Reason,
				)
			}
		}

		if m.opts.EnableJSON {
			if m.opts.JSONFormat == "jsonl" {
				// JSONL: stream immediately
				payload := struct {
					Type string         `json:"type"`
					Data GroupedFinding `json:"data"`
				}{Type: "grouped_finding", Data: group}
				if err := m.jsonEncoder.Encode(payload); err != nil {
					return err
				}
			} else {
				// JSON: buffer for later
				m.bufferedFindings = append(m.bufferedFindings, group)
			}
		}
	}

	return nil
}
