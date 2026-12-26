package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/compozy/compozy/internal/config"
)

const (
	MaxSpeechSegmentRunes       = 600
	MaxSpeechAudioBytes   int64 = 4 << 20
)

var (
	ErrSpeechInvalidText      = errors.New("speech text is empty or invalid")
	ErrSpeechTextTooLarge     = errors.New("speech text exceeds the segment limit")
	ErrSpeechEndpointFailed   = errors.New("speech synthesis endpoint failed")
	ErrSpeechEndpointTimeout  = errors.New("speech synthesis endpoint timed out")
	ErrSpeechUnsupportedAudio = errors.New("speech synthesis endpoint returned invalid or oversized audio")
)

type Synthesizer struct {
	config   config.SessionSpeechConfig
	endpoint string
	client   *http.Client
}

type speechProviderRequest struct {
	Model          string `json:"model"`
	Voice          string `json:"voice"`
	Input          string `json:"input"`
	ResponseFormat string `json:"response_format"`
}

func NewSynthesizer(cfg config.SessionSpeechConfig) (*Synthesizer, error) {
	if !cfg.Enabled() || cfg.Validate() != nil {
		return nil, ErrSpeechEndpointFailed
	}
	endpoint, err := cfg.ParsedEndpoint()
	if err != nil {
		return nil, ErrSpeechEndpointFailed
	}
	transport := &http.Transport{
		DialContext:            speechDialContext,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		TLSHandshakeTimeout:    cfg.Timeout,
		ResponseHeaderTimeout:  cfg.Timeout,
		MaxResponseHeaderBytes: 64 << 10,
	}
	return &Synthesizer{config: cfg, endpoint: endpoint.String(), client: &http.Client{
		Transport:     transport,
		Timeout:       cfg.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// A proxy or a resolver override for localhost must not turn an approved cleartext loopback URL into remote egress.
func speechDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := &net.Dialer{}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(host, "localhost") {
		return dialer.DialContext(ctx, network, address)
	}
	conn, err := dialer.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
	if err == nil {
		return conn, nil
	}
	return dialer.DialContext(ctx, network, net.JoinHostPort("::1", port))
}

func ValidateSpeechText(text string) error {
	if !utf8.ValidString(text) || strings.TrimSpace(text) == "" {
		return ErrSpeechInvalidText
	}
	if utf8.RuneCountInString(text) > MaxSpeechSegmentRunes {
		return ErrSpeechTextTooLarge
	}
	return nil
}

func (s *Synthesizer) Synthesize(ctx context.Context, text string) ([]byte, error) {
	if err := ValidateSpeechText(text); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.config.Timeout)
	defer cancel()
	payload, err := json.Marshal(speechProviderRequest{Model: strings.TrimSpace(s.config.Model), Voice: strings.TrimSpace(s.config.Voice), Input: text, ResponseFormat: "mp3"})
	if err != nil {
		return nil, ErrSpeechEndpointFailed
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, ErrSpeechEndpointFailed
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "audio/mpeg")
	response, err := s.client.Do(req)
	if err != nil {
		return nil, speechTransportError(err)
	}
	defer response.Body.Close()
	return readSpeechAudio(response)
}

func speechTransportError(err error) error {
	if isTimeout(err) {
		return ErrSpeechEndpointTimeout
	}
	return ErrSpeechEndpointFailed
}

func readSpeechAudio(response *http.Response) ([]byte, error) {
	if response.StatusCode != http.StatusOK {
		return nil, ErrSpeechEndpointFailed
	}
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || mediaType != "audio/mpeg" || response.ContentLength > MaxSpeechAudioBytes {
		return nil, ErrSpeechUnsupportedAudio
	}
	audio, err := io.ReadAll(io.LimitReader(response.Body, MaxSpeechAudioBytes+1))
	if err != nil {
		return nil, speechTransportError(err)
	}
	if len(audio) == 0 || int64(len(audio)) > MaxSpeechAudioBytes {
		return nil, ErrSpeechUnsupportedAudio
	}
	return audio, nil
}
