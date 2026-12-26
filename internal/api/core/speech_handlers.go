package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/compozy/compozy/internal/api/contract"
	"github.com/compozy/compozy/internal/apptoken"
	"github.com/compozy/compozy/internal/config"
	"github.com/compozy/compozy/internal/voice"
	"github.com/gin-gonic/gin"
)

const (
	SpeechRequestBodyLimit int64 = 8 << 10
	speechConcurrency            = 2
)

// SpeechAdmission is owned by a daemon and shared by its local and remote handler sets.
type SpeechAdmission struct {
	slots chan struct{}
}

func NewSpeechAdmission() *SpeechAdmission {
	return &SpeechAdmission{slots: make(chan struct{}, speechConcurrency)}
}

var (
	errSpeechDisabled             = errors.New("speech synthesis is not configured")
	errSpeechInvalidRequest       = errors.New("invalid speech synthesis request")
	errSpeechRequestTooLarge      = errors.New("speech request too large")
	errSpeechConfigurationChanged = errors.New("speech configuration changed; confirm the destination again")
	errSpeechBusy                 = errors.New("speech synthesis is busy")
)

func activeSpeechStatus(cfg config.SessionSpeechConfig) contract.SpeechStatusResponse {
	if !cfg.Enabled() || cfg.Validate() != nil {
		return contract.SpeechStatusResponse{}
	}
	endpoint, err := cfg.ParsedEndpoint()
	if err != nil {
		return contract.SpeechStatusResponse{}
	}
	model, voiceName := strings.TrimSpace(cfg.Model), strings.TrimSpace(cfg.Voice)
	destination := endpoint.String()
	// Length-prefix each value so distinct configurations cannot share a concatenated identity.
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%s%d:%s%d:%s:%s", len(destination), destination, len(model), model, len(voiceName), voiceName, cfg.Timeout)))
	return contract.SpeechStatusResponse{Enabled: true, Destination: endpoint.Scheme + "://" + endpoint.Host, ConfigurationID: "sha256:" + hex.EncodeToString(digest[:])}
}

func (h *BaseHandlers) requireSpeechOperator(c *gin.Context) bool {
	if _, app := AppTokenFromContext(c.Request.Context()); app {
		RespondAppTokenError(c, apptoken.ErrRouteForbidden, true)
		return false
	}
	return h.requireOperatorSurface(c, "assistant speech")
}

func (h *BaseHandlers) GetSpeechStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.requireSpeechOperator(c) {
		return
	}
	c.JSON(http.StatusOK, activeSpeechStatus(h.Config.Session.Speech))
}

func (h *BaseHandlers) SynthesizeSpeech(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.requireSpeechOperator(c) {
		return
	}
	cfg := h.Config.Session.Speech
	status := activeSpeechStatus(cfg)
	if !status.Enabled {
		h.respondError(c, http.StatusServiceUnavailable, errSpeechDisabled)
		return
	}
	request, err := readSpeechRequest(c)
	if err != nil {
		if errors.Is(err, errSpeechRequestTooLarge) && c.Request.ProtoMajor == 1 {
			c.Header("Connection", "close")
		}
		h.respondError(c, statusForSpeechError(err), err)
		return
	}
	if request.ConfigurationID != status.ConfigurationID {
		h.respondError(c, http.StatusConflict, errSpeechConfigurationChanged)
		return
	}
	select {
	case h.speechAdmission.slots <- struct{}{}:
		defer func() { <-h.speechAdmission.slots }()
	default:
		h.respondError(c, http.StatusTooManyRequests, errSpeechBusy)
		return
	}
	synth, err := voice.NewSynthesizer(cfg)
	if err != nil {
		h.respondError(c, statusForSpeechError(err), err)
		return
	}
	audio, err := synth.Synthesize(c.Request.Context(), request.Text)
	if err != nil {
		h.respondError(c, statusForSpeechError(err), err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "audio/mpeg", audio)
}

func readSpeechRequest(c *gin.Context) (contract.SpeechRequest, error) {
	var request contract.SpeechRequest
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return request, errSpeechInvalidRequest
	}
	if c.Request.ContentLength > SpeechRequestBodyLimit {
		return request, errSpeechRequestTooLarge
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, SpeechRequestBodyLimit))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return request, errSpeechRequestTooLarge
		}
		return request, errSpeechInvalidRequest
	}
	if !utf8.Valid(body) {
		return request, errSpeechInvalidRequest
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return request, errSpeechInvalidRequest
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return request, errSpeechInvalidRequest
	}
	if request.ConfigurationID == "" {
		return request, errSpeechInvalidRequest
	}
	return request, voice.ValidateSpeechText(request.Text)
}

func statusForSpeechError(err error) int {
	switch {
	case errors.Is(err, errSpeechRequestTooLarge), errors.Is(err, voice.ErrSpeechTextTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, errSpeechInvalidRequest), errors.Is(err, voice.ErrSpeechInvalidText):
		return http.StatusBadRequest
	case errors.Is(err, voice.ErrSpeechEndpointTimeout):
		return http.StatusGatewayTimeout
	default:
		return http.StatusBadGateway
	}
}
