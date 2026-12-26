package core

import (
	"errors"
	"testing"
	"time"

	"github.com/compozy/compozy/internal/api/contract"
	compozyconfig "github.com/compozy/compozy/internal/config"
)

func TestSpeechSettingsFromPayload(t *testing.T) {
	t.Parallel()
	t.Run("Should preserve settings when older clients omit speech", func(t *testing.T) {
		t.Parallel()
		got, err := speechSettingsFromPayload(nil)
		if err != nil || got != nil {
			t.Fatalf("omitted speech = %#v, %v", got, err)
		}
	})
	t.Run("Should round trip trimmed endpoint model voice and timeout", func(t *testing.T) {
		t.Parallel()
		got, err := speechSettingsFromPayload(&contract.SettingsSpeechPayload{Endpoint: " https://tts.example.test/v1/audio/speech ", Model: " tts-1 ", Voice: " alloy ", Timeout: "45s"})
		want := compozyconfig.SessionSpeechConfig{Endpoint: "https://tts.example.test/v1/audio/speech", Model: "tts-1", Voice: "alloy", Timeout: 45 * time.Second}
		if err != nil || got == nil || *got != want {
			t.Fatalf("speech = %#v, %v", got, err)
		}
		roundtrip, err := speechSettingsFromPayload(settingsSpeechPayload(*got))
		if err != nil || roundtrip == nil || *roundtrip != want {
			t.Fatalf("roundtrip = %#v, %v", roundtrip, err)
		}
	})
	t.Run("Should reject unsafe destinations and invalid duration", func(t *testing.T) {
		t.Parallel()
		for _, payload := range []contract.SettingsSpeechPayload{{Endpoint: "http://remote.test/v1/audio/speech", Model: "model", Voice: "voice"}, {Timeout: "soon"}, {Timeout: "0s"}, {Endpoint: "https://tts.example.test/v1/audio/speech"}} {
			if _, err := speechSettingsFromPayload(&payload); !errors.Is(err, ErrSettingsValidation) {
				t.Fatalf("validation error = %v", err)
			}
		}
	})
}
