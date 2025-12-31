package httpclient

import (
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"sync"
	"time"

	utls "github.com/refraction-networking/utls"
	"golang.org/x/net/http2"
	"golang.org/x/net/publicsuffix"

	"github.com/vgo0/parcelius/internal/config"
)

// Client wraps http.Client to attach default headers and timeouts.
type Client struct {
	inner   *http.Client
	headers map[string]string
}

// New constructs a Client from the shared configuration.
func New(cfg config.HTTPConfig) *Client {
	transport := newTransport(cfg.Timeout)

	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		jar = nil
	}

	return &Client{
		inner: &http.Client{
			Timeout:   cfg.Timeout,
			Transport: transport,
			Jar:       jar,
		},
		headers: cfg.DefaultHeaders,
	}
}

// NewRequest builds an HTTP request with context and body helpers.
func (c *Client) NewRequest(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}

	for k, v := range c.headers {
		if req.Header.Get(k) == "" {
			req.Header.Set(k, v)
		}
	}

	return req, nil
}

// Do executes the request using the wrapped client.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	resp, err := c.inner.Do(req)
	if err != nil {
		return nil, err
	}

	switch resp.Header.Get("Content-Encoding") {
	case "gzip":
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			resp.Body.Close()
			return nil, err
		}
		resp.Body = gz
		resp.Header.Del("Content-Encoding")
	case "deflate":
		zr, err := zlib.NewReader(resp.Body)
		if err != nil {
			resp.Body.Close()
			return nil, err
		}
		resp.Body = zr
		resp.Header.Del("Content-Encoding")
	}

	return resp, nil
}

func newTransport(timeout time.Duration) http.RoundTripper {
	dialTimeout := timeout
	if dialTimeout <= 0 {
		dialTimeout = 30 * time.Second
	}
	dialer := &net.Dialer{
		Timeout:   dialTimeout,
		KeepAlive: 30 * time.Second,
	}

	// Custom dialer function used by both HTTP/1.1 and HTTP/2 transports
	dialTLS := func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			host = addr
		}

		// Configure utls with both HTTP/2 and HTTP/1.1 support
		cfg := &utls.Config{
			ServerName: host,
			NextProtos: []string{"h2", "http/1.1"}, // Advertise HTTP/2 first
		}

		uconn := utls.UClient(conn, cfg, utls.HelloFirefox_Auto)
		if err := uconn.HandshakeContext(ctx); err != nil {
			uconn.Close()
			return nil, err
		}

		return uconn, nil
	}

	// Create HTTP/2 transport
	h2Transport := &http2.Transport{
		DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
			return dialTLS(ctx, network, addr)
		},
	}

	// Create HTTP/1.1 transport
	h1Transport := &http.Transport{
		DialContext:           dialer.DialContext,
		DialTLSContext:        dialTLS,
		ResponseHeaderTimeout: 15 * time.Second,
		ForceAttemptHTTP2:     false,
	}

	// Return a custom transport that routes based on negotiated protocol
	return &adaptiveTransport{
		h1:      h1Transport,
		h2:      h2Transport,
		dialTLS: dialTLS,
		dialer:  dialer,
	}
}

// adaptiveTransport switches between HTTP/1.1 and HTTP/2 based on ALPN negotiation
type adaptiveTransport struct {
	h1      *http.Transport
	h2      *http2.Transport
	dialTLS func(ctx context.Context, network, addr string) (net.Conn, error)
	dialer  *net.Dialer

	// Cache protocol decisions per host
	mu        sync.RWMutex
	protocols map[string]string // host -> protocol ("h2" or "http/1.1")
}

func (t *adaptiveTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// For HTTPS, determine which protocol to use
	if req.URL.Scheme == "https" {
		addr := req.URL.Host
		if _, _, err := net.SplitHostPort(addr); err != nil {
			// Add default HTTPS port if not specified
			addr = net.JoinHostPort(addr, "443")
		}

		// Check cache first
		t.mu.RLock()
		if t.protocols == nil {
			t.protocols = make(map[string]string)
		}
		cachedProto, ok := t.protocols[addr]
		t.mu.RUnlock()

		if ok {
			// Use cached protocol decision
			if cachedProto == "h2" {
				return t.h2.RoundTrip(req)
			}
			return t.h1.RoundTrip(req)
		}

		// Dial and check negotiated protocol
		conn, err := t.dialTLS(req.Context(), "tcp", addr)
		if err != nil {
			return nil, err
		}

		// Check what protocol was negotiated
		proto := "http/1.1" // default
		if uconn, ok := conn.(*utls.UConn); ok {
			state := uconn.ConnectionState()
			if state.NegotiatedProtocol == "h2" {
				proto = "h2"
			}
		}
		conn.Close() // Close the test connection

		// Cache the decision
		t.mu.Lock()
		t.protocols[addr] = proto
		t.mu.Unlock()

		// Use the appropriate transport
		if proto == "h2" {
			return t.h2.RoundTrip(req)
		}
	}

	// Default to HTTP/1.1
	return t.h1.RoundTrip(req)
}
