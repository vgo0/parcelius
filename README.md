# Parcelius

[![Tests](https://github.com/vgo0/parcelius/actions/workflows/tests.yml/badge.svg)](https://github.com/vgo0/parcelius/actions/workflows/tests.yml)

A security reconnaissance tool that searches Postman public collections for sensitive data leaks.

## Notes

1. This does not require any API keys or special permissions
2. That said, it uses undocumented APIs and could break at any time
3. It uses uTLS to avoid getting blocked by Cloudflare TLS fingerprinting but that could break
4. The API only returns max 200 of each type (requests, collections, etc...). There is some sorting tricks to try to expand on this number (a tiny bit) but this tool cannot provide an exhaustive search of Postman.
5. The aggressive flag branches out to all connected workspaces, their collections, then requests. It becomes a very wide net and can take awhile and get away from the initial query quite easily.

## Installation

```
go install github.com/vgo0/parcelius/cmd/parcelius@latest
```

## Usage

```
parcelius --query "target.com" [flags]
```

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-query` | (required) | Query string to search across Postman public collections |
| `-text` | `true` | Enable the plain text reporter |
| `-json` | `false` | Enable the JSON reporter |
| `-text-out` | | File to mirror text output (still writes to stdout) |
| `-json-out` | | File to mirror JSON output (required when using both `--text` and `--json`) |
| `-json-format` | `json` | Output format: `json` (single object) or `jsonl` (streaming) |
| `-aggressive` | `false` | Expand into workspace collections |
| `-only-requests` | `false` | Only analyze direct requests, skip workspace collections |
| `-param-pattern` | | Regex filter applied to parameter keys |
| `-value-pattern` | | Regex filter applied to parameter values |
| `-wait` | `250ms` | Delay between HTTP requests |
| `-print-url` | `false` | Print each URL visited during scanning |

## Examples

```
parcelius --query "api.example.com"
parcelius --query "jwt" --aggressive --json --json-out results.json
parcelius --query "internal" --param-pattern "key|token|secret"
```
