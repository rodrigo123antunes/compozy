package config

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The boot configuration and overlay own speech availability; existing dictation remains independent.
func TestSessionSpeechConfig(t *testing.T) {
	t.Parallel()
	t.Run("Should default to disabled with a bounded timeout", func(t *testing.T) {
		t.Parallel()
		cfg := DefaultSessionSpeechConfig()
		if cfg.Enabled() || cfg.Timeout != 30*time.Second || cfg.Validate() != nil {
			t.Fatalf("default speech config = %#v", cfg)
		}
	})
	cases := []struct {
		name, endpoint string
		valid          bool
	}{
		{"Should accept an HTTPS provider", "https://tts.example.test/v1/audio/speech", true},
		{"Should accept literal IPv4 loopback", "http://127.0.0.1:8080/v1/audio/speech", true},
		{"Should accept literal IPv6 loopback", "http://[::1]:8080/v1/audio/speech", true},
		{"Should accept localhost", "http://localhost:8080/v1/audio/speech", true},
		{"Should reject cleartext remote destinations", "http://tts.example.test/v1/audio/speech", false},
		{"Should reject deceptive loopback host", "http://localhost.example.test/v1/audio/speech", false},
		{"Should reject userinfo", "https://user:secret@tts.example.test/v1/audio/speech", false},
		{"Should reject query", "https://tts.example.test/v1/audio/speech?key=secret", false},
		{"Should reject empty query", "https://tts.example.test/v1/audio/speech?", false},
		{"Should reject fragments", "https://tts.example.test/v1/audio/speech#secret", false},
		{"Should reject missing path", "https://tts.example.test", false},
		{"Should reject relative paths", "/v1/audio/speech", false},
		{"Should reject unsupported scheme", "ftp://127.0.0.1/v1/audio/speech", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := DefaultSessionSpeechConfig()
			cfg.Endpoint, cfg.Model, cfg.Voice = tc.endpoint, "tts-1", "alloy"
			err := cfg.Validate()
			if (err == nil) != tc.valid {
				t.Fatalf("Validate() = %v, valid = %t", err, tc.valid)
			}
			if err != nil && strings.Contains(err.Error(), "secret") {
				t.Fatal("validation leaked URL credentials")
			}
		})
	}
	t.Run("Should require model voice and bounded timeout when configured", func(t *testing.T) {
		t.Parallel()
		cfg := DefaultSessionSpeechConfig()
		cfg.Endpoint = "http://127.0.0.1/v1/audio/speech"
		if cfg.Validate() == nil {
			t.Fatal("accepted missing model")
		}
		cfg.Model = "tts-1"
		if cfg.Validate() == nil {
			t.Fatal("accepted missing voice")
		}
		cfg.Voice = "alloy"
		for _, duration := range []time.Duration{0, 500 * time.Millisecond, 2*time.Minute + time.Second} {
			cfg.Timeout = duration
			if cfg.Validate() == nil {
				t.Fatalf("accepted timeout %v", duration)
			}
		}
	})
	t.Run("Should overlay speech separately from existing dictation", func(t *testing.T) {
		t.Parallel()
		paths, err := ResolveHomePathsFrom(filepath.Join(t.TempDir(), "home"))
		if err != nil {
			t.Fatal(err)
		}
		cfg := DefaultWithHome(paths)
		overlay := filepath.Join(t.TempDir(), "overlay.toml")
		writeFile(t, overlay, `
[session.voice]
endpoint = "http://127.0.0.1:8178/v1/audio/transcriptions"
model = "whisper-large"
[session.speech]
endpoint = "http://127.0.0.1:8180/v1/audio/speech"
model = "tts-1"
voice = "alloy"
timeout = "45s"
`)
		if err := ApplyConfigOverlayFile(overlay, &cfg); err != nil {
			t.Fatal(err)
		}
		want := SessionSpeechConfig{Endpoint: "http://127.0.0.1:8180/v1/audio/speech", Model: "tts-1", Voice: "alloy", Timeout: 45 * time.Second}
		if cfg.Session.Speech != want || cfg.Session.Voice.Model != "whisper-large" || !cfg.Session.Voice.Enabled() {
			t.Fatalf("separate voice and speech config = %#v %#v", cfg.Session.Voice, cfg.Session.Speech)
		}
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("Should deny tools both set and unset on the speech trust root", func(t *testing.T) {
		t.Parallel()
		for _, path := range []string{"session.speech", "session.speech.endpoint", "session.speech.model", "session.speech.voice", "session.speech.timeout"} {
			for _, classify := range []func([]string) (PathPolicy, error){ClassifyToolConfigPath, ClassifyToolConfigUnsetPath} {
				policy, err := classify(strings.Split(path, "."))
				if err != nil || policy.Denial != ConfigPathTrustForbidden {
					t.Fatalf("policy for %s = %#v, %v", path, policy, err)
				}
			}
		}
	})
	t.Run("Should omit speech settings from the agent configuration view", func(t *testing.T) {
		t.Parallel()
		paths, err := ResolveHomePathsFrom(filepath.Join(t.TempDir(), "home"))
		if err != nil {
			t.Fatal(err)
		}
		cfg := DefaultWithHome(paths)
		cfg.Session.Speech.Endpoint = "https://tts.example.test/v1/audio/speech"
		cfg.Session.Speech.Model = "tts-1"
		cfg.Session.Speech.Voice = "alloy"
		values := AgentConfigMap(&cfg)
		for _, entry := range FlattenConfigEntries(values) {
			if strings.HasPrefix(entry.Path, "session.speech") {
				t.Fatalf("agent view exposes %s", entry.Path)
			}
		}
		if _, ok := EntryByPath(FlattenConfigEntries(RedactedConfigMap(&cfg)), "session.speech.endpoint"); !ok {
			t.Fatal("operator view lost configured endpoint")
		}
	})
}
