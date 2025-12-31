package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/vgo0/parcelius/internal/app"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		query              string
		enableText         bool
		enableJSON         bool
		textOut            string
		jsonOut            string
		jsonFormat         string
		printURL           bool
		onlyRequests       bool
		aggressiveScanning bool
		paramPattern       string
		valuePattern       string
		waitBetween        time.Duration
	)

	flag.StringVar(&query, "query", "", "Query string to search across Postman public collections.")
	flag.BoolVar(&enableText, "text", true, "Enable the plain text reporter.")
	flag.BoolVar(&enableJSON, "json", false, "Enable the JSON reporter.")
	flag.BoolVar(&aggressiveScanning, "aggressive", false, "Enable aggressive scanning by expanding into workspace collections.")
	flag.BoolVar(&onlyRequests, "only-requests", false, "Only analyze direct requests, skipping workspace collections.")
	flag.StringVar(&textOut, "text-out", "", "Optional file that mirrors all text output while still writing to stdout.")
	flag.StringVar(&jsonOut, "json-out", "", "Optional file that mirrors all JSON output. Required when combining --text and --json.")
	flag.StringVar(&jsonFormat, "json-format", "json", "JSON output format: 'json' (single object, default) or 'jsonl' (JSON Lines streaming).")
	flag.StringVar(&paramPattern, "param-pattern", "", "Regex applied to parameter keys before reporting findings (empty disables filter).")
	flag.StringVar(&valuePattern, "value-pattern", "", "Regex applied to parameter values before reporting findings (empty disables filter).")
	flag.DurationVar(&waitBetween, "wait", time.Millisecond*250, "Time to wait between HTTP requests (e.g. 500ms, 2s).")
	flag.BoolVar(&printURL, "print-url", false, "Print each URL visited during scanning.")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Postman Parser CLI\n\n")
		fmt.Fprintf(flag.CommandLine.Output(), "Usage:\n  parcelius --query \"jwt\" [flags]\n\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	if query == "" {
		return errors.New("missing required --query flag")
	}

	if !enableText && !enableJSON {
		enableText = true
	}

	if enableText && enableJSON && jsonOut == "" {
		return errors.New("cannot stream both text and json reporters to stdout simultaneously; provide --json-out when enabling both")
	}

	opts := app.Options{
		Query:               query,
		EnableText:          enableText,
		EnableJSON:          enableJSON,
		TextFilePath:        textOut,
		JSONFilePath:        jsonOut,
		JSONFormat:          jsonFormat,
		PrintURL:            printURL,
		ParamPattern:        paramPattern,
		ValuePattern:        valuePattern,
		WaitBetweenRequests: waitBetween,
		OnlyRequests:        onlyRequests,
		AggressiveScanning:  aggressiveScanning,
		Stdout:              os.Stdout,
		Stderr:              os.Stderr,
	}

	ctx := context.Background()
	application := app.New()
	return application.Run(ctx, opts)
}
