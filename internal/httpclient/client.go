package httpclient

import (
	"context"
	"io"
	"net/http"
)

// HTTPDoer abstracts HTTP operations for testability.
// Both *Client and mock implementations can satisfy this interface.
type HTTPDoer interface {
	// NewRequest builds an HTTP request with context, applying default headers.
	NewRequest(ctx context.Context, method, url string, body io.Reader) (*http.Request, error)
	// Do executes the request and handles content decompression.
	Do(req *http.Request) (*http.Response, error)
}

// Ensure *Client implements HTTPDoer at compile time.
var _ HTTPDoer = (*Client)(nil)
