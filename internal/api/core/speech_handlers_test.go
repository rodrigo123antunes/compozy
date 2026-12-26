package core_test

// The HTTP handler owns input validation, revision checks and the shared synthesis admission limit.
import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/compozy/compozy/internal/api/contract"
	"github.com/compozy/compozy/internal/api/core"
	"github.com/compozy/compozy/internal/api/testutil"
	"github.com/compozy/compozy/internal/config"
	"github.com/gin-gonic/gin"
)

func newSpeechHandlerEngine(t *testing.T, speech config.SessionSpeechConfig, shared ...*core.SpeechAdmission) *gin.Engine {
	t.Helper()
	cfg := testutil.ConfigForTest(testutil.NewTestHomePaths(t))
	cfg.Session.Speech = speech
	base := &core.BaseHandlerConfig{Config: cfg}
	if len(shared) > 0 {
		base.SpeechAdmission = shared[0]
	}
	handlers := core.NewBaseHandlers(base)
	router := gin.New()
	router.GET(contract.SpeechStatusPath, handlers.GetSpeechStatus)
	router.POST(contract.SpeechSynthesisPath, handlers.SynthesizeSpeech)
	return router
}

func speechConfig(endpoint string) config.SessionSpeechConfig {
	return config.SessionSpeechConfig{Endpoint: endpoint, Model: "test-model", Voice: "test-voice", Timeout: time.Second}
}

func speechStatus(t *testing.T, engine *gin.Engine) contract.SpeechStatusResponse {
	t.Helper()
	recorder := serveVoice(engine, httptest.NewRequestWithContext(t.Context(), http.MethodGet, contract.SpeechStatusPath, nil))
	var status contract.SpeechStatusResponse
	testutil.DecodeJSONResponse(t, recorder, &status)
	if recorder.Code != http.StatusOK || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status response = %d %s", recorder.Code, recorder.Body)
	}
	return status
}

func speechRequest(t *testing.T, ctx context.Context, text, revision string) *http.Request {
	t.Helper()
	body, err := json.Marshal(contract.SpeechRequest{Text: text, ConfigurationID: revision})
	if err != nil {
		t.Fatal(err)
	}
	return rawSpeechRequest(ctx, string(body))
}

func rawSpeechRequest(ctx context.Context, body string) *http.Request {
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, contract.SpeechSynthesisPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func TestSpeechHandlers(t *testing.T) {
	t.Parallel()
	t.Run("Should report disabled without exposing a destination or revision", func(t *testing.T) {
		t.Parallel()
		engine := newSpeechHandlerEngine(t, config.DefaultSessionSpeechConfig())
		status := speechStatus(t, engine)
		if status.Enabled || status.Destination != "" || status.ConfigurationID != "" {
			t.Fatalf("disabled status = %#v", status)
		}
		response := serveVoice(engine, speechRequest(t, t.Context(), "hello", "old"))
		if response.Code != 503 || !strings.Contains(response.Body.String(), "speech") {
			t.Fatalf("disabled synthesis = %d %s", response.Code, response.Body)
		}
	})
	t.Run("Should send only bounded text and configured model and voice without credentials", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if r.Method != "POST" || r.URL.Path != "/v1/audio/speech" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Content-Type") != "application/json" || len(body) != 4 || body["model"] != "test-model" || body["voice"] != "test-voice" || body["input"] != "Olá" || body["response_format"] != "mp3" {
				t.Errorf("unexpected outbound request: %s %s %#v", r.Method, r.URL.Path, body)
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			if _, err := io.WriteString(w, "ID3fixture"); err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(server.Close)
		engine := newSpeechHandlerEngine(t, speechConfig(server.URL+"/v1/audio/speech"))
		status := speechStatus(t, engine)
		if !status.Enabled || status.Destination != server.URL || status.ConfigurationID == "" {
			t.Fatalf("configured status = %#v", status)
		}
		request := speechRequest(t, t.Context(), "Olá", status.ConfigurationID)
		request.Header.Set("Authorization", "Bearer renderer-secret")
		request.Header.Set("Cookie", "session=private")
		response := serveVoice(engine, request)
		if response.Code != 200 || response.Header().Get("Content-Type") != "audio/mpeg" || response.Header().Get("Cache-Control") != "no-store" || response.Body.String() != "ID3fixture" || calls.Load() != 1 {
			t.Fatalf("synthesis = %d %q %#v", response.Code, response.Body, response.Header())
		}
	})
	t.Run("Should reject stale consent invalid fields and oversized text before egress", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(500) }))
		t.Cleanup(server.Close)
		engine := newSpeechHandlerEngine(t, speechConfig(server.URL+"/v1/audio/speech"))
		id := speechStatus(t, engine).ConfigurationID
		cases := []struct {
			name    string
			request *http.Request
			status  int
			message string
		}{
			{"Should deny stale configuration", speechRequest(t, t.Context(), "hello", "old"), 409, "configuration"},
			{"Should deny empty content", speechRequest(t, t.Context(), " \t ", id), 400, "text"},
			{"Should deny more than 600 code points", speechRequest(t, t.Context(), strings.Repeat("界", 601), id), 413, "text"},
			{"Should deny oversized JSON", rawSpeechRequest(t.Context(), strings.Repeat("x", 8193)), 413, "large"},
			{"Should deny a destination override", rawSpeechRequest(t.Context(), `{"text":"hello","configuration_id":"`+id+`","endpoint":"http://elsewhere"}`), 400, "invalid"},
			{"Should deny trailing JSON", rawSpeechRequest(t.Context(), `{"text":"hello","configuration_id":"`+id+`"} {}`), 400, "invalid"},
			{"Should deny invalid UTF-8", rawSpeechRequest(t.Context(), `{"text":"`+string([]byte{0xff})+`","configuration_id":"`+id+`"}`), 400, "invalid"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				response := serveVoice(engine, tc.request)
				if response.Code != tc.status || !strings.Contains(response.Body.String(), tc.message) {
					t.Fatalf("response=%d %s, want %d %q", response.Code, response.Body, tc.status, tc.message)
				}
			})
		}
		t.Cleanup(func() {
			if calls.Load() != 0 {
				t.Errorf("invalid requests reached endpoint %d times", calls.Load())
			}
		})
	})
	t.Run("Should cap active synthesis and release permits when requests cancel", func(t *testing.T) {
		t.Parallel()
		started := make(chan struct{}, 2)
		canceled := make(chan struct{}, 2)
		release := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					return
				}
			}
			select {
			case started <- struct{}{}:
			case <-r.Context().Done():
				return
			}
			select {
			case <-r.Context().Done():
				canceled <- struct{}{}
			case <-release:
				w.Header().Set("Content-Type", "audio/mpeg")
				if _, err := io.WriteString(w, "ID3fixture"); err != nil {
					t.Error(err)
				}
			}
		}))
		t.Cleanup(server.Close)
		t.Cleanup(func() { close(release) })
		cfg := speechConfig(server.URL + "/v1/audio/speech")
		cfg.Timeout = 10 * time.Second
		admission := core.NewSpeechAdmission()
		engine := newSpeechHandlerEngine(t, cfg, admission)
		remote := newSpeechHandlerEngine(t, cfg, admission)
		id := speechStatus(t, engine).ConfigurationID
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan struct{}, 2)
		for _, transport := range []*gin.Engine{engine, remote} {
			go func() { serveVoice(transport, speechRequest(t, ctx, "hello", id)); done <- struct{}{} }()
		}
		for range 2 {
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("request did not start")
			}
		}
		busy := serveVoice(remote, speechRequest(t, t.Context(), "busy", id))
		if busy.Code != 429 || !strings.Contains(busy.Body.String(), "busy") {
			t.Fatalf("busy = %d %s", busy.Code, busy.Body)
		}
		cancel()
		for range 2 {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("canceled request did not finish")
			}
			select {
			case <-canceled:
			case <-time.After(5 * time.Second):
				t.Fatal("remote request did not cancel")
			}
		}
		checkCtx, checkCancel := context.WithCancel(t.Context())
		defer checkCancel()
		checkDone := make(chan struct{}, 1)
		go func() { serveVoice(engine, speechRequest(t, checkCtx, "retry", id)); checkDone <- struct{}{} }()
		select {
		case <-started:
			checkCancel()
		case <-time.After(5 * time.Second):
			t.Fatal("released permit not reusable")
		}
		select {
		case <-checkDone:
		case <-time.After(5 * time.Second):
			t.Fatal("retry did not stop")
		}
	})
}
