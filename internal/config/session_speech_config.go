package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultSessionSpeechTimeout = 30 * time.Second
	MinSessionSpeechTimeout     = time.Second
	MaxSessionSpeechTimeout     = 2 * time.Minute
)

// SessionSpeechConfig is the operator's optional text-to-speech destination.
type SessionSpeechConfig struct {
	Endpoint string        `toml:"endpoint"`
	Model    string        `toml:"model"`
	Voice    string        `toml:"voice"`
	Timeout  time.Duration `toml:"timeout"`
}

func DefaultSessionSpeechConfig() SessionSpeechConfig {
	return SessionSpeechConfig{Timeout: DefaultSessionSpeechTimeout}
}

func (c SessionSpeechConfig) Enabled() bool { return strings.TrimSpace(c.Endpoint) != "" }

func (c SessionSpeechConfig) Validate() error {
	if c.Timeout < MinSessionSpeechTimeout || c.Timeout > MaxSessionSpeechTimeout {
		return fmt.Errorf("session.speech.timeout must be between %s and %s", MinSessionSpeechTimeout, MaxSessionSpeechTimeout)
	}
	if !c.Enabled() {
		return nil
	}
	if strings.TrimSpace(c.Model) == "" {
		return fmt.Errorf("session.speech.model is required when the endpoint is set")
	}
	if strings.TrimSpace(c.Voice) == "" {
		return fmt.Errorf("session.speech.voice is required when the endpoint is set")
	}
	_, err := c.ParsedEndpoint()
	return err
}

// ParsedEndpoint validates the configured destination without echoing a URL that may contain secrets.
func (c SessionSpeechConfig) ParsedEndpoint() (*url.URL, error) {
	raw := strings.TrimSpace(c.Endpoint)
	endpoint, err := url.Parse(raw)
	if err != nil || endpoint.Hostname() == "" || endpoint.Opaque != "" || endpoint.Path == "" || endpoint.Path == "/" {
		return nil, fmt.Errorf("session.speech.endpoint must be an absolute URL with a speech path")
	}
	if endpoint.User != nil || endpoint.ForceQuery || endpoint.RawQuery != "" || strings.Contains(raw, "#") {
		return nil, fmt.Errorf("session.speech.endpoint must not contain credentials, a query, or a fragment")
	}
	switch endpoint.Scheme {
	case urlSchemeHTTPS:
	case marketplaceSchemeHTTP:
		host := endpoint.Hostname()
		ip, err := netip.ParseAddr(host)
		if !strings.EqualFold(host, "localhost") && (err != nil || !ip.IsLoopback()) {
			return nil, fmt.Errorf("session.speech.endpoint requires HTTPS outside loopback")
		}
	default:
		return nil, fmt.Errorf("session.speech.endpoint must use HTTPS or loopback HTTP")
	}
	return endpoint, nil
}
