package settings

import (
	"context"
	"slices"
	"testing"
	"time"

	compozyconfig "github.com/compozy/compozy/internal/config"
	"github.com/compozy/compozy/internal/config/lifecycle"
)

func TestGeneralSettingsSpeech(t *testing.T) {
	t.Parallel()
	t.Run("Should persist restart-required speech without modifying dictation or omitted settings", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()
		home := testHomePaths(t)
		writeFile(t, home.ConfigFile, baseSettingsConfig()+`
[session.voice]
endpoint = "http://127.0.0.1:8178/v1/audio/transcriptions"
model = "whisper-large"
`)
		db, err := openSettingsTestGlobalDB(ctx, t, home.DatabaseFile)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := db.Close(context.WithoutCancel(ctx)); err != nil {
				t.Error(err)
			}
		})
		service := testService(t, home, Dependencies{ApplyRecords: NewConfigApplyRecordRepository(db.DB(), nil)})
		cfg, err := compozyconfig.LoadForHome(home)
		if err != nil {
			t.Fatal(err)
		}
		general := generalSettingsFromConfig(&cfg)
		speech := compozyconfig.SessionSpeechConfig{Endpoint: "http://127.0.0.1:8180/v1/audio/speech", Model: "tts-1", Voice: "alloy", Timeout: 45 * time.Second}
		general.Speech = &speech
		want := []string{"session.speech.endpoint", "session.speech.model", "session.speech.voice", "session.speech.timeout"}
		if changed := diffGeneralSettings(&cfg, general); !slices.Equal(changed, want) {
			t.Fatalf("changes = %v, want %v", changed, want)
		}
		result, err := service.ApplySection(WithMutationSource(ctx, "http"), SectionUpdateRequest{Section: SectionGeneral, General: &general})
		if err != nil {
			t.Fatal(err)
		}
		if !result.RestartRequired || result.Record.Lifecycle != lifecycle.RestartRequired {
			t.Fatalf("apply = %#v", result)
		}
		updated, err := compozyconfig.LoadForHome(home)
		if err != nil {
			t.Fatal(err)
		}
		if updated.Session.Speech != speech || updated.Session.Voice != cfg.Session.Voice {
			t.Fatalf("speech or voice changed unexpectedly: %#v %#v", updated.Session.Speech, updated.Session.Voice)
		}
		general.Speech = nil
		if _, err := service.UpdateSection(ctx, SectionUpdateRequest{Section: SectionGeneral, General: &general}); err != nil {
			t.Fatal(err)
		}
		replayed, err := compozyconfig.LoadForHome(home)
		if err != nil {
			t.Fatal(err)
		}
		if replayed.Session.Speech != speech {
			t.Fatalf("omitted block altered speech: %#v", replayed.Session.Speech)
		}
		off := compozyconfig.DefaultSessionSpeechConfig()
		general.Speech = &off
		if _, err := service.UpdateSection(ctx, SectionUpdateRequest{Section: SectionGeneral, General: &general}); err != nil {
			t.Fatal(err)
		}
		cleared, err := compozyconfig.LoadForHome(home)
		if err != nil {
			t.Fatal(err)
		}
		if cleared.Session.Speech != off || cleared.Session.Voice != cfg.Session.Voice {
			t.Fatalf("disable = %#v, voice = %#v", cleared.Session.Speech, cleared.Session.Voice)
		}
	})
}
