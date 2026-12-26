package config

import "time"

type sessionSpeechOverlay struct {
	Endpoint *string        `toml:"endpoint"`
	Model    *string        `toml:"model"`
	Voice    *string        `toml:"voice"`
	Timeout  *time.Duration `toml:"timeout"`
}

func (o sessionSpeechOverlay) Apply(dst *SessionSpeechConfig) {
	if o.Endpoint != nil {
		dst.Endpoint = *o.Endpoint
	}
	if o.Model != nil {
		dst.Model = *o.Model
	}
	if o.Voice != nil {
		dst.Voice = *o.Voice
	}
	if o.Timeout != nil {
		dst.Timeout = *o.Timeout
	}
}
