package core

import (
	"fmt"
	"strings"
	"time"

	"github.com/compozy/compozy/internal/api/contract"
	compozyconfig "github.com/compozy/compozy/internal/config"
)

func settingsSpeechPayload(value compozyconfig.SessionSpeechConfig) *contract.SettingsSpeechPayload {
	return &contract.SettingsSpeechPayload{Endpoint: value.Endpoint, Model: value.Model, Voice: value.Voice, Timeout: value.Timeout.String()}
}

func speechSettingsFromPayload(payload *contract.SettingsSpeechPayload) (*compozyconfig.SessionSpeechConfig, error) {
	if payload == nil {
		return nil, nil
	}
	speech := compozyconfig.DefaultSessionSpeechConfig()
	speech.Endpoint = strings.TrimSpace(payload.Endpoint)
	speech.Model = strings.TrimSpace(payload.Model)
	speech.Voice = strings.TrimSpace(payload.Voice)
	if raw := strings.TrimSpace(payload.Timeout); raw != "" {
		timeout, err := time.ParseDuration(raw)
		if err != nil {
			return nil, NewSettingsValidationError(fmt.Errorf("general.config.speech.timeout must be a duration"))
		}
		speech.Timeout = timeout
	}
	if err := speech.Validate(); err != nil {
		return nil, NewSettingsValidationError(err)
	}
	return &speech, nil
}
