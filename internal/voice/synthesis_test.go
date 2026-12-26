package voice

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/compozy/compozy/internal/config"
)

func synthesisConfig(endpoint string) config.SessionSpeechConfig {
	return config.SessionSpeechConfig{Endpoint: endpoint, Model: "model", Voice: "voice", Timeout: time.Second}
}

func TestSynthesizer(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{"Should reject upstream errors without reading the provider cause", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(500)
			if _, err := io.WriteString(w, "private provider body"); err != nil {
				return
			}
		}, ErrSpeechEndpointFailed},
		{"Should reject wrong MIME", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			if _, err := io.WriteString(w, "private provider body"); err != nil {
				return
			}
		}, ErrSpeechUnsupportedAudio},
		{"Should reject empty audio", func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Type", "audio/mpeg") }, ErrSpeechUnsupportedAudio},
		{"Should reject oversized audio", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "audio/mpeg")
			if _, err := io.WriteString(w, strings.Repeat("a", int(MaxSpeechAudioBytes)+1)); err != nil {
				return
			}
		}, ErrSpeechUnsupportedAudio},
		{"Should time out an unresponsive provider", func(_ http.ResponseWriter, r *http.Request) {
			_, err := io.Copy(io.Discard, r.Body)
			if err != nil {
				return
			}
			<-r.Context().Done()
		}, ErrSpeechEndpointTimeout},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(tc.handler)
			t.Cleanup(server.Close)
			synth, err := NewSynthesizer(synthesisConfig(server.URL + "/v1/audio/speech"))
			if err != nil {
				t.Fatal(err)
			}
			audio, err := synth.Synthesize(t.Context(), "private input")
			if !errors.Is(err, tc.want) || len(audio) != 0 || strings.Contains(err.Error(), "private") {
				t.Fatalf("synthesis returned %d bytes, %v; want %v", len(audio), err, tc.want)
			}
		})
	}
	t.Run("Should refuse redirects without contacting the redirected host", func(t *testing.T) {
		t.Parallel()
		var hits atomic.Int32
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.WriteHeader(200) }))
		t.Cleanup(target.Close)
		redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
		}))
		t.Cleanup(redirect.Close)
		synth, err := NewSynthesizer(synthesisConfig(redirect.URL + "/v1/audio/speech"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := synth.Synthesize(t.Context(), "private input"); !errors.Is(err, ErrSpeechEndpointFailed) || hits.Load() != 0 {
			t.Fatalf("redirect result %v, target hits %d", err, hits.Load())
		}
	})
	t.Run("Should skip a canceled request", func(t *testing.T) {
		t.Parallel()
		var hits atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.WriteHeader(500) }))
		t.Cleanup(server.Close)
		synth, err := NewSynthesizer(synthesisConfig(server.URL + "/v1/audio/speech"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := synth.Synthesize(ctx, "hello"); err == nil || hits.Load() != 0 {
			t.Fatalf("cancel = %v, hits = %d", err, hits.Load())
		}
	})
}
