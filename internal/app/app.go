package app

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/vgo0/parcelius/internal/config"
	"github.com/vgo0/parcelius/internal/httpclient"
	"github.com/vgo0/parcelius/internal/postman"
	"github.com/vgo0/parcelius/internal/progress"
	"github.com/vgo0/parcelius/internal/report"
)

// Options captures all CLI-provided configuration for a run.
type Options struct {
	Query               string
	EnableText          bool
	EnableJSON          bool
	TextFilePath        string
	JSONFilePath        string
	JSONFormat          string // "json" (default) or "jsonl"
	Verbose             bool
	PrintURL            bool
	ParamPattern        string
	ValuePattern        string
	OnlyRequests        bool
	AggressiveScanning  bool
	WaitBetweenRequests time.Duration
	Stdout              io.Writer
	Stderr              io.Writer
}

// App wires together configuration, networking, progress, and reporting.
type App struct {
	cfg config.Config
}

// New constructs an App with default configuration.
func New() *App {
	return &App{cfg: config.Load()}
}

// Run executes a full query workflow.
func (a *App) Run(ctx context.Context, opts Options) error {
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	if opts.Stderr == nil {
		opts.Stderr = io.Discard
	}

	progressUI, err := progress.New(progress.Options{
		Writer: opts.Stderr,
	})
	if err != nil {
		return err
	}
	progressUI.Banner(a.cfg.AppName, a.cfg.Version)

	reporter, err := report.NewManager(report.Options{
		EnableText:   opts.EnableText,
		EnableJSON:   opts.EnableJSON,
		TextFilePath: opts.TextFilePath,
		JSONFilePath: opts.JSONFilePath,
		JSONFormat:   opts.JSONFormat,
		Stdout:       opts.Stdout,
	})
	if err != nil {
		return err
	}
	defer reporter.Close(context.Background()) // best-effort close

	start := time.Now()

	client := httpclient.New(a.cfg.HTTP)
	var paramRegex, valueRegex *regexp.Regexp
	if opts.ParamPattern != "" {
		paramRegex, err = regexp.Compile(opts.ParamPattern)
		if err != nil {
			return fmt.Errorf("invalid --param-pattern: %w", err)
		}
	}
	if opts.ValuePattern != "" {
		valueRegex, err = regexp.Compile(opts.ValuePattern)
		if err != nil {
			return fmt.Errorf("invalid --value-pattern: %w", err)
		}
	}
	service := postman.NewService(client, a.cfg.APIBaseURL, postman.ServiceOptions{
		WaitBetweenRequests: opts.WaitBetweenRequests,
		ParamPattern:        paramRegex,
		ValuePattern:        valueRegex,
		PrintURL:            opts.PrintURL,
	})

	progressUI.Milestone("Starting reconnaissance for query: " + opts.Query)
	reconSection := progressUI.Section("Reconnaissance")
	reconSection.Updatef("Query: %s", opts.Query)

	recon, err := service.ReconData(ctx, opts.Query, opts.OnlyRequests, opts.AggressiveScanning, reconSection)
	if err != nil {
		reconSection.Fail(err)
		return err
	}
	reconSection.Success(fmt.Sprintf("%d workspaces | %d teams | %d collections | %d direct requests", len(recon.Workspaces), len(recon.Teams), len(recon.Collections), len(recon.Requests)))
	progressUI.Milestone(fmt.Sprintf("Reconnaissance complete: %d workspaces, %d teams, %d collections, %d direct requests", len(recon.Workspaces), len(recon.Teams), len(recon.Collections), len(recon.Requests)))

	// Scan direct requests found in search
	var directRequestsScan postman.ScanResult
	if len(recon.Requests) > 0 {
		directRequestsSection := progressUI.Section("Analyzing direct requests")
		directRequestsScan, err = service.ScanRequests(ctx, recon.Requests, directRequestsSection)
		if err != nil {
			directRequestsSection.Fail(err)
			return err
		}
		directRequestsSection.Success(fmt.Sprintf("%d requests analyzed", directRequestsScan.Requests))
	}

	// Discover and scan workspace collections
	var workspacesScan postman.ScanResult
	var discovery postman.DiscoveryResult
	if !opts.OnlyRequests {
		discoverySection := progressUI.Section("Discovering workspace elements")
		discovery, err := service.DiscoverCollections(ctx, recon.Workspaces, discoverySection)
		if err != nil {
			discoverySection.Fail(err)
			return err
		}
		discoverySection.Success(fmt.Sprintf("%d collections | %d environments", len(discovery.Collections), discovery.Environments))
		progressUI.Milestone(fmt.Sprintf("Discovery complete: %d collections, %d environments", len(discovery.Collections), discovery.Environments))

		if len(discovery.Collections) > 0 {
			scanSection := progressUI.Section("Analyzing collections")
			workspacesScan, err = service.ScanCollections(ctx, discovery.Collections, scanSection)
			if err != nil {
				scanSection.Fail(err)
				return err
			}
			scanSection.Success(fmt.Sprintf("%d requests analyzed", workspacesScan.Requests))
		}
	} else {
		progressUI.Milestone("Skipping workspace discovery and scanning due to --only-requests flag")
	}

	// Combine findings from both direct requests and workspace collections
	allFindings := append([]postman.Finding{}, directRequestsScan.Findings...)
	allFindings = append(allFindings, workspacesScan.Findings...)
	totalRequests := directRequestsScan.Requests + workspacesScan.Requests

	progressUI.Milestone(fmt.Sprintf("Analysis complete: %d total requests analyzed, %d findings", totalRequests, len(allFindings)))

	stats := report.RunStats{
		Query:                  opts.Query,
		StartedAt:              start,
		CompletedAt:            time.Now(),
		WorkspacesDiscovered:   len(recon.Workspaces),
		TeamsDiscovered:        len(recon.Teams),
		CollectionsScanned:     len(discovery.Collections),
		EnvironmentsDiscovered: discovery.Environments,
		RequestsAnalyzed:       totalRequests,
		FindingsCount:          len(allFindings),
	}

	if err := reporter.WriteSummary(ctx, stats); err != nil {
		return err
	}

	// Convert postman.Finding to report.Finding and write grouped output
	reportFindings := make([]report.Finding, len(allFindings))
	for i, finding := range allFindings {
		reportFindings[i] = report.Finding{
			Collection: finding.Collection,
			Request:    finding.Request,
			URL:        finding.URL,
			Location:   finding.Location,
			Parameter:  finding.Parameter,
			Value:      finding.Value,
			Reason:     finding.Reason,
		}
	}

	if err := reporter.WriteGroupedFindings(ctx, reportFindings); err != nil {
		return err
	}

	return nil
}
