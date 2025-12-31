package config

import "time"

// Config centralizes static settings for the CLI.
type Config struct {
	AppName    string
	Version    string
	APIBaseURL string
	HTTP       HTTPConfig
}

// HTTPConfig captures outbound request behavior.
type HTTPConfig struct {
	Timeout        time.Duration
	DefaultHeaders map[string]string
}

// Load returns the default configuration used by the CLI.
func Load() Config {
	return Config{
		AppName:    "Parcelius",
		Version:    "0.1.0",
		APIBaseURL: "https://www.postman.com/_api/ws/proxy",
		HTTP: HTTPConfig{
			Timeout: 30 * time.Second,
			DefaultHeaders: map[string]string{
				"Accept":                    "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
				"Accept-Language":           "en-US,en;q=0.5",
				"Accept-Encoding":           "gzip, deflate",
				"Content-Type":              "application/json",
				"User-Agent":                "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:146.0) Gecko/20100101 Firefox/146.0",
				"Origin":                    "https://www.postman.com",
				"Referer":                   "https://www.postman.com/",
				"Connection":                "keep-alive",
				"Pragma":                    "no-cache",
				"Cache-Control":             "no-cache",
				"DNT":                       "1",
				"Sec-Fetch-Dest":            "document",
				"Sec-Fetch-Mode":            "navigate",
				"Sec-Fetch-Site":            "none",
				"Sec-GPC":                   "1",
				"TE":                        "Trailers",
				"Upgrade-Insecure-Requests": "1",
				"Priority":                  "u=0, i",
			},
		},
	}
}
