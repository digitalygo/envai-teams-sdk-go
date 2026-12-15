package envai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

type EventAgent struct {
	InstanceID string  `json:"instance_id"`
	Name       string  `json:"name"`
	Role       string  `json:"role"`
	ParentID   *string `json:"parent_id"`
	Model      string  `json:"model,omitempty"`
}
type Event struct {
	taskID       string
	originTurnID string
	V            int             `json:"v"`
	ID           string          `json:"id"`
	Seq          int64           `json:"seq"`
	TS           string          `json:"ts"`
	ChatID       string          `json:"chat_id"`
	TurnID       *string         `json:"turn_id"`
	Agent        *EventAgent     `json:"agent"`
	Type         string          `json:"type"`
	Data         json.RawMessage `json:"data"`
	Raw          json.RawMessage `json:"-"`
}

func (e Event) Terminal() bool {
	return e.Type == "turn.completed" || e.Type == "turn.cancelled" || e.Type == "turn.failed"
}

// Typed reports whether the event type is a known member of the contract union
// with a typed payload. An unknown additive type stays a plain envelope and
// keeps its payload verbatim.
func (e Event) Typed() bool {
	payload, err := e.TypedPayload()
	if err != nil {
		return false
	}
	_, raw := payload.(json.RawMessage)
	return !raw
}

// TaskEvent returns the outer task identity of a task.event wrapper. The outer
// task_id and origin_turn_id are never replaced by the inner event. Identity
// fields are read from their exact canonical keys only: Go's struct decoding
// also matches keys case-insensitively, so a case-variant additive field must
// never hydrate (or override) the outer identity, event type or payload.
// Ordinary additive fields are ignored and the payload stays verbatim.
func (e Event) TaskEvent() (NativeTaskEvent, bool) {
	if e.Type != "task.event" {
		return NativeTaskEvent{}, false
	}
	if bytes.Equal(bytes.TrimSpace(e.Data), []byte("null")) {
		return NativeTaskEvent{}, true
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(e.Data, &fields) != nil || fields == nil {
		return NativeTaskEvent{}, false
	}
	stringField := func(key string) (string, bool) {
		raw, ok := fields[key]
		if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return "", true
		}
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return "", false
		}
		return value, true
	}
	var wrapper NativeTaskEvent
	var ok bool
	if wrapper.TaskID, ok = stringField("task_id"); !ok {
		return NativeTaskEvent{}, false
	}
	if wrapper.OriginTurnID, ok = stringField("origin_turn_id"); !ok {
		return NativeTaskEvent{}, false
	}
	if wrapper.EventType, ok = stringField("event_type"); !ok {
		return NativeTaskEvent{}, false
	}
	if raw, present := fields["event_payload"]; present {
		wrapper.EventPayload = append(json.RawMessage(nil), raw...)
	}
	return wrapper, true
}

// TaskEventInner is the decoded inner event of a task.event wrapper.
type TaskEventInner struct {
	Type string
	// Payload is the typed model of a known inner event type and the verbatim
	// inner JSON for an unknown one.
	Payload any
	Typed   bool
}

// Inner decodes the inner event of a task.event wrapper. A known inner type is
// validated against its contract definition; an unknown inner type is preserved
// verbatim and reported with Typed false.
func (w NativeTaskEvent) Inner() (TaskEventInner, error) {
	if w.EventType == "" || len(w.EventPayload) == 0 {
		return TaskEventInner{}, &ProtocolError{"task event wrapper omitted its inner event"}
	}
	inner := Event{Type: w.EventType, Data: w.EventPayload}
	payload, err := inner.TypedPayload()
	if err != nil {
		return TaskEventInner{}, err
	}
	if _, raw := payload.(json.RawMessage); raw {
		return TaskEventInner{Type: w.EventType, Payload: payload, Typed: false}, nil
	}
	if err = validateDefinition("events.json", w.EventType, w.EventPayload); err != nil {
		return TaskEventInner{}, err
	}
	return TaskEventInner{Type: w.EventType, Payload: payload, Typed: true}, nil
}
func Payload[T any](e Event) (T, error) { var v T; err := json.Unmarshal(e.Data, &v); return v, err }

// DecodeEvent validates before hydration. A v3 stream can replay untouched numeric v2
// records, but null-bearing v2 events always fail the immutable legacy schema.
func DecodeEvent(b []byte) (Event, error) {
	if !utf8.Valid(b) {
		return Event{}, &ProtocolError{"event bytes are not valid UTF-8"}
	}
	var envelope struct {
		V    int             `json:"v"`
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(b, &envelope) != nil {
		return Event{}, &ProtocolError{"invalid event JSON"}
	}
	file := "events.json"
	if envelope.V == 2 {
		file = "events-v2.json"
	} else if envelope.V != 3 {
		return Event{}, &ProtocolError{"unsupported event version"}
	}
	if err := validateDefinition(file, "Event", b); err != nil {
		return Event{}, err
	}
	switch envelope.Type {
	case "turn.completed", "turn.cancelled", "turn.failed", "agent.tool.complete", "agent.done":
		if err := validateCostFields(envelope.Data, envelope.V == 3); err != nil {
			return Event{}, err
		}
	}
	var event Event
	if err := json.Unmarshal(b, &event); err != nil {
		return Event{}, &ProtocolError{"invalid event envelope"}
	}
	if event.Type == "turn.anonymization.started" || event.Type == "turn.anonymization.finished" || event.Type == "turn.dictionary.delta" {
		if event.V != 3 || !eventPayloadTurnMatches(event) {
			return Event{}, &ProtocolError{"privacy event does not match its envelope"}
		}
	}
	if event.Terminal() {
		var privacy struct {
			Anonymize bool `json:"anonymize"`
		}
		if json.Unmarshal(event.Data, &privacy) != nil || (privacy.Anonymize && !eventPayloadTurnMatches(event)) {
			return Event{}, &ProtocolError{"terminal privacy event does not match its envelope"}
		}
	}
	event.Raw = append(json.RawMessage(nil), b...)
	return event, nil
}

func eventPayloadTurnMatches(event Event) bool {
	var payload struct {
		TurnID string `json:"turn_id"`
	}
	return event.TurnID != nil && json.Unmarshal(event.Data, &payload) == nil && payload.TurnID == *event.TurnID
}

type SSEDecoder struct {
	reader    *bufio.Reader
	limit     int
	first     bool
	skipLF    bool
	strictEOF bool
}

func NewSSEDecoder(r io.Reader, maxBytes int) *SSEDecoder {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	return &SSEDecoder{reader: bufio.NewReader(r), limit: maxBytes, first: true}
}
func (d *SSEDecoder) Next() (string, error) {
	var data []string
	size := 0
	for {
		line, err := d.line()
		if err != nil {
			if d.strictEOF && err == io.EOF && size > 0 {
				return "", io.ErrUnexpectedEOF
			}
			return "", err
		}
		size += len(line) + 1
		if size > d.limit {
			return "", &ProtocolError{"SSE frame exceeds configured limit"}
		}
		if d.first {
			line = strings.TrimPrefix(line, "\xef\xbb\xbf")
			d.first = false
		}
		if line == "" {
			if len(data) > 0 {
				return strings.Join(data, "\n"), nil
			}
			size = 0
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		if field == "data" {
			data = append(data, value)
		}
	}
}
func (d *SSEDecoder) line() (string, error) {
	var b []byte
	for {
		c, err := d.reader.ReadByte()
		if err != nil {
			if d.strictEOF && err == io.EOF && len(b) > 0 {
				return "", io.ErrUnexpectedEOF
			}
			return "", err
		}
		if d.skipLF {
			d.skipLF = false
			if c == '\n' {
				continue
			}
		}
		if c == '\r' {
			d.skipLF = true
			return string(b), nil
		}
		if c == '\n' {
			return string(b), nil
		}
		b = append(b, c)
		if len(b) > d.limit {
			return "", &ProtocolError{"SSE line exceeds configured limit"}
		}
	}
}
