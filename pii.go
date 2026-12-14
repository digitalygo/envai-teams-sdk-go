package envai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"unicode/utf8"
)

const piiCapability = "pii_anonymization"

// DictionaryRecoveryResponse holds exactly one of the chat-wide dictionary
// or a turn-scoped delta. Dictionary values are sensitive and must not be logged.
type DictionaryRecoveryResponse struct {
	Chat *ChatDictionaryResponse
	Turn *TurnDictionaryResponse
}

func (r *DictionaryRecoveryResponse) UnmarshalJSON(b []byte) error {
	if err := validateDefinition("openapi.json", "DictionaryRecoveryResponse", b); err != nil {
		return &ProtocolError{"invalid dictionary recovery response"}
	}
	var shape struct {
		TurnID string `json:"turn_id"`
	}
	if err := json.Unmarshal(b, &shape); err != nil {
		return &ProtocolError{"invalid dictionary recovery response"}
	}
	var out DictionaryRecoveryResponse
	if shape.TurnID == "" {
		out.Chat = new(ChatDictionaryResponse)
		if err := json.Unmarshal(b, out.Chat); err != nil {
			return &ProtocolError{"invalid chat dictionary"}
		}
	} else {
		out.Turn = new(TurnDictionaryResponse)
		if err := json.Unmarshal(b, out.Turn); err != nil {
			return &ProtocolError{"invalid turn dictionary"}
		}
	}
	*r = out
	return nil
}

func (r DictionaryRecoveryResponse) checkScope(params map[string]any) error {
	chat, _ := params["chat_id"].(string)
	turn, hasTurn := params["turn_id"].(string)
	if (!hasTurn && r.Chat != nil && r.Chat.ChatID == chat) ||
		(hasTurn && r.Turn != nil && r.Turn.ChatID == chat && r.Turn.TurnID == turn) {
		return nil
	}
	return &CompatibilityError{Reason: "dictionary recovery did not match the requested scope"}
}

func (c *Client) checkDictionaryRead(ctx context.Context, params map[string]any) error {
	if c.config.LegacyReadOnly {
		return &CompatibilityError{Reason: "dictionary recovery requires contract 3"}
	}
	if turn, ok := params["turn_id"]; ok && turn == "" {
		return errors.New("envai: dictionary turn_id must be nonempty when provided")
	}
	caps, err := c.GetCapabilities(ctx, GetCapabilitiesParams{})
	if err != nil {
		return &CompatibilityError{Reason: "dictionary recovery capability preflight failed"}
	}
	if !featureAdvertised(caps.Features, piiCapability) {
		return &CompatibilityError{Reason: "server does not advertise " + piiCapability}
	}
	return nil
}

func messagePrivacy(fields map[string]json.RawMessage) (bool, error) {
	var protected bool
	if raw, ok := fields["anonymize"]; ok {
		switch string(bytes.TrimSpace(raw)) {
		case "true":
			protected = true
		case "false":
		default:
			return false, errors.New("envai: anonymize must be boolean")
		}
	}
	if raw, ok := fields["dictionary"]; ok {
		if err := validateDefinition("openapi.json", "PIIDictionary", raw); err != nil {
			return false, errors.New("envai: dictionary does not satisfy the placeholder and value constraints")
		}
		var dictionary PIIDictionary
		if err := json.Unmarshal(raw, &dictionary); err != nil {
			return false, errors.New("envai: dictionary must be an object")
		}
		// A dictionary is only valid together with anonymize=true. The refusal is
		// local and sends nothing at all, not even a capability preflight, so a
		// dictionary value never reaches the wire when the caller did not affirm
		// anonymize.
		if len(dictionary) != 0 && !protected {
			return false, &LocalUnsupportedError{Reason: "a dictionary requires anonymize=true"}
		}
		totalRunes := 0
		for _, value := range dictionary {
			totalRunes += utf8.RuneCountInString(value)
			if totalRunes > 1048576 {
				return false, errors.New("envai: dictionary exceeds the aggregate character limit")
			}
		}
	}
	if raw, ok := fields["attachment_ids"]; ok {
		var attachments []string
		if json.Unmarshal(raw, &attachments) != nil || attachments == nil {
			return false, errors.New("envai: attachment_ids must be an array, not null")
		}
	}
	return protected, nil
}

// protectedResolverCapabilities are the turn-side capabilities that resolve a
// protected attachment: protected text, protected OCR and direct text. They are
// server capabilities of a protected turn and are never upload modes.
var protectedResolverCapabilities = []string{
	"chat_attachment_protected_text",
	"chat_attachment_ocr_pii",
	"chat_attachment_direct_text_pii",
}

// protectedResolverAdvertised reports whether the advertisement carries at least
// one explicit protected attachment resolver.
func protectedResolverAdvertised(features []string) bool {
	for _, capability := range protectedResolverCapabilities {
		if featureAdvertised(features, capability) {
			return true
		}
	}
	return false
}

func protectedMessage(body any) bool {
	raw, err := json.Marshal(body)
	if err != nil {
		return false
	}
	var fields map[string]json.RawMessage
	return json.Unmarshal(raw, &fields) == nil && bytes.Equal(bytes.TrimSpace(fields["anonymize"]), []byte("true"))
}

// validateProtectedAcceptance confirms a protected message acknowledgment
// from its exact canonical keys only: the canonical anonymize must be present
// and true, and the canonical turn_id must be a non-empty string, already
// held to the contract pattern by the definition validation above. Go's
// struct decoding also matches keys case-insensitively and lets the later key
// win, so a case-variant alias of either key is an ambiguous, unconfirmed
// acknowledgment rather than a confirmation.
func validateProtectedAcceptance(status int, b []byte) error {
	const reason = "protected message acceptance did not confirm privacy; do not retry an uncertain mutation"
	if status != http.StatusAccepted || validateDefinition("openapi.json", "ChatMessageAccepted", b) != nil {
		return &CompatibilityError{Reason: reason}
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil || fields == nil {
		return &CompatibilityError{Reason: reason}
	}
	if !bytes.Equal(bytes.TrimSpace(fields["anonymize"]), []byte("true")) ||
		len(aliasedKeys(fields, "anonymize")) > 0 || len(aliasedKeys(fields, "turn_id")) > 0 {
		return &CompatibilityError{Reason: reason}
	}
	var turnID string
	if json.Unmarshal(fields["turn_id"], &turnID) != nil || turnID == "" {
		return &CompatibilityError{Reason: reason}
	}
	return nil
}

func sanitizeDictionaryFailure(err error) error {
	var api *APIError
	var compatibility *CompatibilityError
	var transport *TransportError
	switch {
	case errors.As(err, &compatibility):
		return &CompatibilityError{Reason: "dictionary recovery contract is unavailable or unconfirmed"}
	case errors.As(err, &api):
		// The classification is derived from the HTTP status alone. A failed
		// privacy read is not a safe channel for server text: the returned type,
		// code, message and details stay out of the surfaced error.
		return &APIError{Status: api.Status}
	case errors.As(err, &transport):
		cause := errors.New("dictionary request failed")
		if errors.Is(err, context.Canceled) {
			cause = context.Canceled
		} else if errors.Is(err, context.DeadlineExceeded) {
			cause = context.DeadlineExceeded
		}
		return &TransportError{Operation: "recoverChatDictionary", Cause: cause}
	default:
		return &ProtocolError{"dictionary recovery failed"}
	}
}
