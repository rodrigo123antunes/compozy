package core_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/compozy/compozy/internal/agentidentity"
	"github.com/compozy/compozy/internal/api/contract"
	"github.com/compozy/compozy/internal/api/core"
	"github.com/compozy/compozy/internal/apptoken"
	compozyconfig "github.com/compozy/compozy/internal/config"
	settingspkg "github.com/compozy/compozy/internal/settings"
	"github.com/gin-gonic/gin"
)

func TestSpeechSettingsAppTokenAccess(t *testing.T) {
	t.Parallel()
	speech := compozyconfig.SessionSpeechConfig{
		Endpoint: "https://speech.example.test/v1/audio/speech", Model: "model", Voice: "voice", Timeout: 30 * time.Second,
	}
	service := &stubSettingsService{
		GetSectionFn: func(_ context.Context, req settingspkg.SectionRequest) (settingspkg.SectionEnvelope, error) {
			return settingspkg.SectionEnvelope{
				Section: settingspkg.SectionGeneral, Scope: settingspkg.ScopeUser,
				AvailableScopes: []settingspkg.ScopeKind{settingspkg.ScopeUser},
				General:         &settingspkg.GeneralSection{Settings: settingspkg.GeneralSettings{Speech: &speech}},
			}, nil
		},
	}
	fixture := newSettingsHandlerFixture(t, "api-core-http", service, nil)
	app := gin.New()
	app.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(core.ContextWithAppToken(c.Request.Context(), apptoken.Token{ID: "apt_speech"}))
		c.Next()
	})
	agent := gin.New()
	agent.Use(func(c *gin.Context) {
		c.Request.Header.Set(agentidentity.HeaderSessionID, "sess-agent")
		c.Request.Header.Set(agentidentity.HeaderAgent, "coder")
		c.Next()
	})
	for _, router := range []*gin.Engine{app, agent} {
		router.GET("/api/settings/general", fixture.Handlers.GetSettingsGeneral)
		router.PATCH("/api/settings/general", fixture.Handlers.UpdateSettingsGeneral)
		router.GET(contract.SpeechStatusPath, fixture.Handlers.GetSpeechStatus)
		router.POST(contract.SpeechSynthesisPath, fixture.Handlers.SynthesizeSpeech)
	}
	for _, tc := range []struct {
		name       string
		router     *gin.Engine
		wantSpeech bool
	}{
		{"operator", fixture.Engine, true},
		{"app token", app, false},
		{"agent", agent, false},
	} {
		response := performRequest(t, tc.router, http.MethodGet, "/api/settings/general", nil)
		if response.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, body=%s", tc.name, response.Code, response.Body.String())
		}
		var payload contract.SettingsGeneralResponse
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if (payload.Config.Speech != nil) != tc.wantSpeech {
			t.Fatalf("%s: speech = %#v, presence want %v", tc.name, payload.Config.Speech, tc.wantSpeech)
		}
	}
	config := map[string]any{
		"limits":          map[string]any{"max_concurrent_agents": 2},
		"permissions":     map[string]any{"mode": "approve-reads"},
		"session_timeout": "0s",
		"http":            map[string]any{"host": "127.0.0.1", "port": 2123},
		"daemon":          map[string]any{"socket": "/tmp/compozy.sock"},
		"redact":          map[string]any{"enabled": true},
		"speech":          contract.SettingsSpeechPayload{Endpoint: speech.Endpoint, Model: speech.Model, Voice: speech.Voice, Timeout: "30s"},
	}
	for _, router := range []*gin.Engine{app, agent} {
		response := performRequest(t, router, http.MethodPatch, "/api/settings/general", mustJSON(t, map[string]any{"config": config}))
		if response.Code != http.StatusForbidden || service.ApplySectionCalls != 0 {
			t.Fatalf("nonoperator speech update: status=%d, applies=%d body=%s", response.Code, service.ApplySectionCalls, response.Body.String())
		}
		for _, op := range []struct{ method, path string }{{http.MethodGet, contract.SpeechStatusPath}, {http.MethodPost, contract.SpeechSynthesisPath}} {
			denied := performRequest(t, router, op.method, op.path, nil)
			if denied.Code != http.StatusForbidden || denied.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("nonoperator speech route %s: status=%d, body=%s", op.path, denied.Code, denied.Body.String())
			}
		}
	}
	delete(config, "speech")
	response := performRequest(t, app, http.MethodPatch, "/api/settings/general", mustJSON(t, map[string]any{"config": config}))
	if response.Code != http.StatusOK || service.ApplySectionCalls != 1 || service.LastUpdateSectionRequest.General.Speech != nil {
		t.Fatalf("unrelated app general update: status=%d, applies=%d body=%s", response.Code, service.ApplySectionCalls, response.Body.String())
	}
}
