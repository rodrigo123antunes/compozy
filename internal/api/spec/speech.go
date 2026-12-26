package spec

import "github.com/compozy/compozy/internal/api/contract"

func speechOperations() []OperationSpec {
	return []OperationSpec{
		{
			Method: httpMethodGet, Path: contract.SpeechStatusPath, OperationID: "getSpeechStatus",
			Summary: "Report the configured assistant speech destination", Tags: []string{specSessionsKey}, AppAccess: AppAccessDenied, Transports: []Transport{TransportHTTP},
			Responses: []ResponseSpec{{Status: 200, Description: "Speech availability and configuration revision", Body: contract.SpeechStatusResponse{}}},
		},
		{
			Method: httpMethodPost, Path: contract.SpeechSynthesisPath, OperationID: "synthesizeSpeech",
			Summary: "Synthesize one assistant speech segment through the confirmed endpoint", Tags: []string{specSessionsKey}, AppAccess: AppAccessDenied, Transports: []Transport{TransportHTTP}, RequestBody: contract.SpeechRequest{},
			Responses: []ResponseSpec{
				{Status: 200, Description: "Synthesized MP3 audio", Body: binaryResponse{}, ContentType: "audio/mpeg"},
				{Status: 400, Description: "Invalid speech request", Body: contract.ErrorPayload{}},
				{Status: 409, Description: "Speech configuration changed", Body: contract.ErrorPayload{}},
				{Status: 413, Description: "Speech request exceeds the limit", Body: contract.ErrorPayload{}},
				{Status: 429, Description: "Speech synthesis is busy", Body: contract.ErrorPayload{}},
				{Status: 502, Description: "Speech endpoint failure or invalid audio", Body: contract.ErrorPayload{}},
				{Status: 503, Description: "Speech synthesis is not configured", Body: contract.ErrorPayload{}},
				{Status: 504, Description: "Speech endpoint timeout", Body: contract.ErrorPayload{}},
			},
		},
	}
}
