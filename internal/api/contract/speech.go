package contract

const (
	SpeechStatusPath    = "/api/voice/speech"
	SpeechSynthesisPath = "/api/voice/speech/synthesis"
)

// SpeechStatusResponse describes the active daemon configuration, not a pending settings draft.
type SpeechStatusResponse struct {
	Enabled         bool   `json:"enabled"`
	Destination     string `json:"destination,omitempty"`
	ConfigurationID string `json:"configuration_id,omitempty"`
}

// SpeechRequest accepts one visible segment and the configuration explicitly confirmed by the operator.
type SpeechRequest struct {
	Text            string `json:"text"`
	ConfigurationID string `json:"configuration_id"`
}
