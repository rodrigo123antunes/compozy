package cli

import (
	"strings"
	"testing"

	"github.com/compozy/compozy/internal/agentidentity"
)

func TestConfigSpeechOperatorVisibility(t *testing.T) {
	t.Parallel()
	deps, home := newStoppedDaemonTestDeps(t)
	const endpoint = "https://speech.example.test/v1/audio/speech"
	writeFile(t, home.ConfigFile, "[session.speech]\nendpoint = \""+endpoint+"\"\nmodel = \"model\"\nvoice = \"voice\"\ntimeout = \"30s\"\n")
	out, _, err := executeRootCommand(t, deps, "config", "get", "--scope", "user", "session.speech.endpoint", "-o", "json")
	if err != nil || !strings.Contains(out, endpoint) {
		t.Fatalf("operator config get: out=%s err=%v", out, err)
	}
	deps.getenv = func(key string) string {
		if key == agentidentity.EnvAgent {
			return "coder"
		}
		return ""
	}
	for _, command := range [][]string{{"show"}, {"list"}, {"get", "--scope", "user", "session"}} {
		args := append([]string{"config"}, command...)
		args = append(args, "-o", "json")
		out, _, err := executeRootCommand(t, deps, args...)
		if err != nil || strings.Contains(out, endpoint) || strings.Contains(out, "\"speech\"") || strings.Contains(out, "session.speech.") {
			t.Fatalf("agent config %v: out contains speech=%t err=%v", command, strings.Contains(out, endpoint), err)
		}
	}
	_, _, err = executeRootCommand(t, deps, "config", "get", "--scope", "user", "session.speech.endpoint", "-o", "json")
	if err == nil {
		t.Fatal("agent directly read operator speech endpoint")
	}
}
