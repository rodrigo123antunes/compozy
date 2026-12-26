package settings

import compozyconfig "github.com/compozy/compozy/internal/config"

const sectionsSpeechKey = "speech"

func diffSpeechSettings(current compozyconfig.SessionSpeechConfig, desired *compozyconfig.SessionSpeechConfig) []string {
	if desired == nil || current == *desired {
		return nil
	}
	prefix := sectionsSessionKey + "." + sectionsSpeechKey + "."
	var changed []string
	if current.Endpoint != desired.Endpoint {
		changed = append(changed, prefix+"endpoint")
	}
	if current.Model != desired.Model {
		changed = append(changed, prefix+"model")
	}
	if current.Voice != desired.Voice {
		changed = append(changed, prefix+"voice")
	}
	if current.Timeout != desired.Timeout {
		changed = append(changed, prefix+"timeout")
	}
	return changed
}

func applySpeechSettings(editor *compozyconfig.OverlayEditor, speech compozyconfig.SessionSpeechConfig) error {
	path := func(key string) []string { return []string{sectionsSessionKey, sectionsSpeechKey, key} }
	for _, entry := range []struct{ key, value string }{{"endpoint", speech.Endpoint}, {"model", speech.Model}, {"voice", speech.Voice}} {
		if err := setOrDeleteValue(editor, path(entry.key), entry.value); err != nil {
			return err
		}
	}
	return editor.SetValue(path("timeout"), speech.Timeout.String())
}
