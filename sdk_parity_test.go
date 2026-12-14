package envai

// The shared, language-neutral parity corpus
// (evidence/sdk-parity-accepted.json, revision 3) is consumed here through the
// real public transport: an httptest loopback server, the public client
// constructor and the public operation, stream and waiter entry points only.
//
// The harness serves every scripted header and query verbatim: it never adds,
// mirrors or removes an acknowledgment and it never rewrites a checkpoint.
// Three rules follow from the frozen fixture:
//
//  1. Native tasks are opted into per case. A case that scripts
//     X-Envai-Extensions: native-tasks-v1 is an opted-in case and the client
//     sends the extension; every other case runs without it.
//  2. The second read starts before expiry. Hold its after_deadline response
//     until the original capability request's waiter deadline has passed.
//  3. Cases without a harness block use a 10 ms poll interval and a 2 s
//     deadline, the bounds the fixture documents for waiter cases.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	parityCorpusPath     = "testdata/parity/sdk-parity-accepted.json"
	parityCorpusSHA256   = "fd3f1f8f276dea9e20c39db7bac8ddc645df4af627196083d9724f7b89043e02"
	parityCorpusID       = "sdk-parity-accepted"
	parityCorpusRevision = 3
	parityServerPin      = "942e61b745914617d2c146ace2a4b311850729f7"
	parityCaseCount      = 53
	paritySyntheticKey   = "parity-synthetic-project-key"
)

type parityCorpus struct {
	Schema              string                     `json:"schema"`
	CorpusID            string                     `json:"corpus_id"`
	Frozen              bool                       `json:"frozen"`
	ServerPin           string                     `json:"server_pin"`
	Revision            int                        `json:"revision"`
	Constants           map[string]string          `json:"constants"`
	CapabilityDocuments map[string]json.RawMessage `json:"capability_documents"`
	Cases               []parityCase               `json:"cases"`

	rawDocument []byte
}

type parityCase struct {
	ID              string            `json:"id"`
	Group           string            `json:"group"`
	Operation       string            `json:"operation"`
	Summary         string            `json:"summary"`
	Routes          []parityRoute     `json:"routes"`
	Request         *parityRequest    `json:"request"`
	Harness         *parityHarness    `json:"harness"`
	Expect          parityExpect      `json:"expect"`
	Client          parityClient      `json:"client"`
	ValidationLayer map[string]string `json:"validation_layer"`
	ServerTruth     map[string]any    `json:"server_truth"`
}

type parityRoute struct {
	Method     string           `json:"method"`
	Path       string           `json:"path"`
	Responses  []parityResponse `json:"responses"`
	RepeatLast bool             `json:"repeat_last"`
	served     int
}

type parityResponse struct {
	Status        int               `json:"status"`
	Headers       map[string]string `json:"headers"`
	Body          json.RawMessage   `json:"body"`
	BodyRef       string            `json:"body_ref"`
	AfterDeadline bool              `json:"after_deadline"`
	SSE           *struct {
		Frames []string `json:"frames"`
	} `json:"sse"`
}

type parityRequest struct {
	Method     string                     `json:"method"`
	Path       string                     `json:"path"`
	Headers    map[string]string          `json:"headers"`
	Query      map[string]string          `json:"query"`
	Multipart  map[string]json.RawMessage `json:"multipart"`
	Body       json.RawMessage            `json:"body"`
	Assertions []parityAssertion          `json:"assertions"`
}

type parityAssertion struct {
	Kind    string          `json:"kind"`
	Name    string          `json:"name"`
	Pointer string          `json:"pointer"`
	Value   json.RawMessage `json:"value"`
}

type parityHarness struct {
	PollIntervalMS       int `json:"poll_interval_ms"`
	TimeoutMS            int `json:"timeout_ms"`
	CancelAfterTaskReads int `json:"cancel_after_task_reads"`
}

type parityExpect struct {
	Outcome         string              `json:"outcome"`
	Match           []parityMatch       `json:"match"`
	Present         []string            `json:"present"`
	Absent          []string            `json:"absent"`
	ResponseHeaders []parityHeader      `json:"response_headers"`
	Events          []parityEventExpect `json:"events"`
	Error           *parityErrorExpect  `json:"error"`
	Wire            *parityWire         `json:"wire"`
}

type parityMatch struct {
	Path   string          `json:"path"`
	Equals json.RawMessage `json:"equals"`
}

type parityHeader struct {
	Name   string `json:"name"`
	Equals string `json:"equals"`
}

type parityEventExpect struct {
	Index int             `json:"index"`
	Typed bool            `json:"typed"`
	Inner json.RawMessage `json:"inner_typed_event"`
	Match []parityMatch   `json:"match"`
}

type parityErrorExpect struct {
	Category                  string   `json:"category"`
	HTTPStatus                int      `json:"http_status"`
	ErrorType                 string   `json:"error_type"`
	ErrorCode                 string   `json:"error_code"`
	Reason                    string   `json:"reason"`
	OutcomeUnknown            bool     `json:"outcome_unknown"`
	MustNotSendRequest        bool     `json:"must_not_send_request"`
	Classification            string   `json:"classification"`
	ClassificationDerivedFrom string   `json:"classification_derived_from"`
	MustNotSurface            []string `json:"must_not_surface"`
}

type parityWire struct {
	ZeroWire            bool     `json:"zero_wire"`
	AllowedOperations   []string `json:"allowed_operations"`
	ForbiddenOperations []string `json:"forbidden_operations"`
	MaxTaskReads        *int     `json:"max_task_reads"`
}

type parityClient struct {
	Entry struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
		Mode string `json:"mode"`
	} `json:"entry"`
	Arguments map[string]json.RawMessage `json:"arguments"`
	Omit      []string                   `json:"omit"`
}

type parityRecorded struct {
	Operation      string
	Method         string
	Path           string
	Query          url.Values
	Header         http.Header
	Body           []byte
	Parts          map[string][]string
	Files          map[string][]string
	ResponseStatus int
	ResponseHeader http.Header
}

type parityHarnessServer struct {
	tc                parityCase
	server            *httptest.Server
	mu                sync.Mutex
	requests          []*parityRecorded
	ops               []string
	cancel            context.CancelFunc
	deadline          time.Time
	terminalStarted   time.Time
	terminalAttempted time.Time
}

func newParityServer(t *testing.T, corpus *parityCorpus, tc parityCase) *parityHarnessServer {
	t.Helper()
	// Resolve fixture references before the waiter starts its clock.
	for _, route := range tc.Routes {
		for i, response := range route.Responses {
			if response.BodyRef != "" {
				body, err := corpus.resolvePointer(response.BodyRef)
				if err != nil {
					t.Fatalf("%s: %v", tc.ID, err)
				}
				route.Responses[i].Body = body
			}
		}
	}
	h := &parityHarnessServer{tc: tc}
	h.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record := &parityRecorded{
			Method: r.Method,
			Path:   strings.TrimPrefix(r.URL.Path, "/api/v1"),
			Query:  r.URL.Query(),
			Header: r.Header.Clone(),
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		record.Body = body
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			record.Parts, record.Files = parityMultipartParts(t, r.Header.Get("Content-Type"), body)
		}

		route := h.match(record)
		if route == nil {
			w.WriteHeader(http.StatusNotImplemented)
			fmt.Fprint(w, `{"error":{"type":"unscripted","message":"no route"}}`)
			record.ResponseStatus = http.StatusNotImplemented
			h.append(record)
			t.Errorf("%s: unscripted request %s %s", tc.ID, record.Method, record.Path)
			return
		}
		response := h.next(t, route)
		// Every scripted header is served verbatim; the harness never adds,
		// mirrors or removes an acknowledgment.
		for name, value := range response.Headers {
			w.Header().Set(name, value)
		}
		record.ResponseStatus = response.Status
		record.ResponseHeader = w.Header().Clone()
		// Publish before the first flush or gate: the caller can return from
		// a stream or time out before this handler finishes writing.
		cancel := h.append(record)
		if response.AfterDeadline {
			// Keep the handler alive even when net/http closes the connection.
			h.mu.Lock()
			h.terminalStarted = time.Now()
			deadline := h.deadline
			h.mu.Unlock()
			time.Sleep(time.Until(deadline) + time.Millisecond)
		}
		w.WriteHeader(response.Status)
		if response.SSE != nil {
			flusher, _ := w.(http.Flusher)
			for _, frame := range response.SSE.Frames {
				io.WriteString(w, frame)
				if flusher != nil {
					flusher.Flush()
				}
			}
		} else if len(response.Body) > 0 {
			w.Write(response.Body)
		}
		if response.AfterDeadline {
			h.mu.Lock()
			h.terminalAttempted = time.Now()
			h.mu.Unlock()
			return
		}
		if cancel != nil {
			cancel()
		}
		if response.SSE != nil && strings.HasPrefix(record.Path, "/atp/v3/") {
			// A contract 3 stream stays open; a contract 2 read is a finite
			// historical snapshot and ends with the response.
			<-r.Context().Done()
		}
	}))
	t.Cleanup(h.server.Close)
	return h
}

// append publishes a finished record and returns the caller cancellation to
// trigger when the scripted task-read bound is reached.
func (h *parityHarnessServer) append(record *parityRecorded) context.CancelFunc {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.requests = append(h.requests, record)
	if h.tc.Harness == nil || h.tc.Harness.CancelAfterTaskReads <= 0 || !strings.Contains(record.Path, "/tasks/") {
		return nil
	}
	reads := 0
	for _, seen := range h.requests {
		if strings.Contains(seen.Path, "/tasks/") {
			reads++
		}
	}
	if reads >= h.tc.Harness.CancelAfterTaskReads {
		return h.cancel
	}
	return nil
}

func (h *parityHarnessServer) match(record *parityRecorded) *parityRoute {
	for i := range h.tc.Routes {
		route := &h.tc.Routes[i]
		if route.Method == record.Method && route.Path == record.Path {
			return route
		}
	}
	return nil
}

func (h *parityHarnessServer) next(t *testing.T, route *parityRoute) parityResponse {
	h.mu.Lock()
	defer h.mu.Unlock()
	if route.served >= len(route.Responses) {
		if !route.RepeatLast || len(route.Responses) == 0 {
			t.Errorf("%s: route %s %s exhausted without repeat_last", h.tc.ID, route.Method, route.Path)
			return parityResponse{Status: http.StatusNotImplemented}
		}
		return route.Responses[len(route.Responses)-1]
	}
	response := route.Responses[route.served]
	route.served++
	return response
}

const lateTerminalCase = "independent.timeout.terminal_after_deadline"

func (h *parityHarnessServer) assertLateTerminal(t *testing.T, value any) {
	t.Helper()
	h.server.Close() // Join the handler even if the client stopped receiving.
	h.mu.Lock()
	defer h.mu.Unlock()
	if value != (NativeTask{}) || len(h.requests) != 3 || strings.Join(h.ops, ",") != "getCapabilities,getDetachedTask,getDetachedTask" {
		t.Fatalf("late result=%+v requests=%d operations=%v", value, len(h.requests), h.ops)
	}
	if h.terminalStarted.IsZero() || !h.terminalStarted.Before(h.deadline) || !h.terminalAttempted.After(h.deadline) {
		t.Fatalf("terminal start=%v deadline=%v attempt=%v", h.terminalStarted, h.deadline, h.terminalAttempted)
	}
	t.Logf("reads=2, terminal GET started %v before deadline, completed write attempted %v after deadline", h.deadline.Sub(h.terminalStarted), h.terminalAttempted.Sub(h.deadline))
}

func (c *parityCorpus) resolvePointer(ref string) ([]byte, error) {
	var current any
	if err := json.Unmarshal(c.rawDocument, &current); err != nil {
		return nil, err
	}
	for _, segment := range strings.Split(ref, "/") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("pointer %s is not an object path", ref)
		}
		current, ok = object[segment]
		if !ok {
			return nil, fmt.Errorf("pointer %s segment %s missing", ref, segment)
		}
	}
	return json.Marshal(current)
}

func parityMultipartParts(t *testing.T, contentType string, body []byte) (map[string][]string, map[string][]string) {
	t.Helper()
	parts := map[string][]string{}
	files := map[string][]string{}
	media, params, err := mime.ParseMediaType(contentType)
	if err != nil || media != "multipart/form-data" {
		return parts, files
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err != nil {
			return parts, files
		}
		content, _ := io.ReadAll(part)
		if part.FileName() != "" {
			files[part.FormName()] = append(files[part.FormName()], part.FileName())
			continue
		}
		parts[part.FormName()] = append(parts[part.FormName()], string(content))
	}
}

func (h *parityHarnessServer) recorded() []*parityRecorded {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*parityRecorded, len(h.requests))
	copy(out, h.requests)
	for i := range out {
		if i < len(h.ops) {
			out[i].Operation = h.ops[i]
		}
	}
	return out
}

func (h *parityHarnessServer) observe(o RequestObservation) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ops = append(h.ops, o.Operation)
}

func (h *parityHarnessServer) client(t *testing.T) *Client {
	t.Helper()
	httpClient := h.server.Client()
	if h.tc.ID == lateTerminalCase {
		transport := httpClient.Transport
		httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			deadline, ok := r.Context().Deadline()
			h.mu.Lock()
			if h.deadline.IsZero() {
				h.deadline = deadline
			}
			if !ok || !deadline.Equal(h.deadline) || time.Until(deadline) > time.Duration(h.tc.Harness.TimeoutMS)*time.Millisecond {
				t.Errorf("unexpected waiter deadline %v, original %v", deadline, h.deadline)
			}
			h.mu.Unlock()
			return transport.RoundTrip(r)
		})
	}
	c, err := New(Config{
		BaseURL:        h.server.URL,
		APIKey:         paritySyntheticKey,
		AllowHTTP:      true,
		NativeTasks:    h.nativeTasks(),
		RetryDelay:     time.Millisecond,
		Observer:       h.observe,
		HTTPClient:     httpClient,
		RequestTimeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// nativeTasks reports whether this case opts into native tasks. An opted-in
// case scripts X-Envai-Extensions: native-tasks-v1 on its request and answers;
// every other case runs without the extension.
func (h *parityHarnessServer) nativeTasks() bool {
	if h.tc.Request != nil && h.tc.Request.Headers["X-Envai-Extensions"] == "native-tasks-v1" {
		return true
	}
	for _, route := range h.tc.Routes {
		for _, response := range route.Responses {
			if response.Headers["X-Envai-Extensions"] == "native-tasks-v1" {
				return true
			}
		}
	}
	return false
}

func loadParityCorpus(t *testing.T) *parityCorpus {
	t.Helper()
	raw, err := os.ReadFile(parityCorpusPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != parityCorpusSHA256 {
		t.Fatalf("frozen corpus digest mismatch: %s", hex.EncodeToString(sum[:]))
	}
	var corpus parityCorpus
	if err = json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	corpus.rawDocument = raw
	if !corpus.Frozen || corpus.CorpusID != parityCorpusID || corpus.Revision != parityCorpusRevision || corpus.ServerPin != parityServerPin || len(corpus.Cases) != parityCaseCount {
		t.Fatalf("unexpected corpus identity: frozen=%v id=%s revision=%d pin=%s cases=%d", corpus.Frozen, corpus.CorpusID, corpus.Revision, corpus.ServerPin, len(corpus.Cases))
	}
	return &corpus
}

func (c *parityCorpus) constant(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var reference string
	if err := json.Unmarshal(raw, &reference); err != nil {
		t.Fatalf("constant reference %s: %v", raw, err)
	}
	name := strings.TrimPrefix(reference, "$constants.")
	value, ok := c.Constants[name]
	if !ok {
		t.Fatalf("unknown constant %s", name)
	}
	return value
}

func (c *parityCorpus) resolveArg(t *testing.T, tc parityCase, name string) (json.RawMessage, bool) {
	t.Helper()
	for _, omitted := range tc.Client.Omit {
		if omitted == name {
			return nil, false
		}
	}
	raw, ok := tc.Client.Arguments[name]
	if !ok {
		return nil, false
	}
	return c.resolveConstants(t, raw), true
}

// resolveConstants replaces every "$constants.<name>" reference inside a raw
// argument, including nested objects such as a delegation receipt.
func (c *parityCorpus) resolveConstants(t *testing.T, raw json.RawMessage) json.RawMessage {
	t.Helper()
	var document any
	if json.Unmarshal(raw, &document) != nil {
		return raw
	}
	var walk func(any) any
	walk = func(value any) any {
		switch typed := value.(type) {
		case string:
			if strings.HasPrefix(typed, "$constants.") {
				name := strings.TrimPrefix(typed, "$constants.")
				resolved, ok := c.Constants[name]
				if !ok {
					t.Fatalf("unknown constant %s", name)
				}
				return resolved
			}
			return typed
		case map[string]any:
			for key, child := range typed {
				typed[key] = walk(child)
			}
			return typed
		case []any:
			for i, child := range typed {
				typed[i] = walk(child)
			}
			return typed
		}
		return value
	}
	encoded, err := json.Marshal(walk(document))
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func (c *parityCorpus) argString(t *testing.T, tc parityCase, name string) string {
	t.Helper()
	raw, ok := c.resolveArg(t, tc, name)
	if !ok {
		t.Fatalf("%s: missing argument %s", tc.ID, name)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("%s: argument %s: %v", tc.ID, name, err)
	}
	return value
}

func TestSharedSDKParityCorpus(t *testing.T) {
	corpus := loadParityCorpus(t)
	consumed := map[string]bool{}
	for _, tc := range corpus.Cases {
		tc := tc
		t.Run(tc.ID, func(t *testing.T) {
			consumed[tc.ID] = true
			runParityCase(t, corpus, tc)
		})
	}
	if len(consumed) != parityCaseCount {
		t.Fatalf("consumed %d case ids, want %d", len(consumed), parityCaseCount)
	}
	for _, tc := range corpus.Cases {
		if !consumed[tc.ID] {
			t.Fatalf("case %s was never consumed", tc.ID)
		}
	}
}

func runParityCase(t *testing.T, corpus *parityCorpus, tc parityCase) {
	t.Helper()
	h := newParityServer(t, corpus, tc)
	c := h.client(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h.mu.Lock()
	h.cancel = cancel
	h.mu.Unlock()

	value, events, err := parityInvoke(t, ctx, corpus, h, c, tc)

	if tc.ID == lateTerminalCase {
		h.assertLateTerminal(t, value)
	}
	requests := h.recorded()
	parityAssertWire(t, tc, requests)
	parityAssertRequest(t, tc, requests)
	parityAssertResumeIsNotAWireField(t, tc, requests)
	if tc.Expect.Outcome == "error" {
		parityAssertError(t, tc, err, requests)
		return
	}
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", tc.ID, err)
	}
	parityAssertResult(t, tc, value, requests)
	parityAssertEvents(t, tc, events)
}

// parityAssertResumeIsNotAWireField pins the language-neutral resume argument:
// it acknowledges a same-runtime resume for a nonzero cursor and is never a
// wire field.
func parityAssertResumeIsNotAWireField(t *testing.T, tc parityCase, requests []*parityRecorded) {
	t.Helper()
	if _, ok := tc.Client.Arguments["resume"]; !ok {
		return
	}
	for _, request := range requests {
		if request.Query.Has("resume") || request.Header.Get("resume") != "" || bytes.Contains(request.Body, []byte(`"resume"`)) {
			t.Errorf("%s: resume reached the wire", tc.ID)
		}
	}
}

func parityInvoke(t *testing.T, ctx context.Context, corpus *parityCorpus, h *parityHarnessServer, c *Client, tc parityCase) (any, []Event, error) {
	t.Helper()
	switch tc.Client.Entry.Kind {
	case "operation":
		switch tc.Client.Entry.ID {
		case "createApiKey":
			_, err := c.CreateAPIKey(ctx, CreateAPIKeyParams{Body: APIKeyCreate{Name: corpus.argString(t, tc, "name")}})
			return nil, nil, err
		case "listApiKeys":
			_, err := c.ListAPIKeys(ctx, ListAPIKeysParams{})
			return nil, nil, err
		case "deleteApiKey":
			return nil, nil, c.DeleteAPIKey(ctx, DeleteAPIKeyParams{KeyID: corpus.argString(t, tc, "api_key_id")})
		case "uploadChatAttachment":
			var file struct {
				Filename    string `json:"filename"`
				ContentType string `json:"content_type"`
				Bytes       int    `json:"bytes"`
			}
			raw, ok := corpus.resolveArg(t, tc, "file")
			if !ok || json.Unmarshal(raw, &file) != nil {
				t.Fatalf("%s: file argument", tc.ID)
			}
			upload := AttachmentUpload{File: MultipartPart{Name: "file", Filename: file.Filename, ContentType: file.ContentType, Data: bytes.Repeat([]byte("x"), file.Bytes)}}
			if mode, ok := corpus.resolveArg(t, tc, "mode"); ok {
				var value string
				if json.Unmarshal(mode, &value) != nil {
					t.Fatalf("%s: mode argument", tc.ID)
				}
				upload.Mode = Present(AttachmentMode(value))
			}
			parts, err := upload.Parts()
			if err != nil {
				return nil, nil, err
			}
			out, err := c.UploadChatAttachment(ctx, UploadChatAttachmentParams{
				WorkspaceID:    corpus.argString(t, tc, "workspace_id"),
				ChatID:         corpus.argString(t, tc, "chat_id"),
				IdempotencyKey: corpus.argString(t, tc, "idempotency_key"),
				Body:           parts,
			})
			return out, nil, err
		case "sendChatMessage":
			body := ChatMessageRequest{Message: corpus.argString(t, tc, "message")}
			if raw, ok := corpus.resolveArg(t, tc, "attachment_ids"); ok {
				var ids []string
				if json.Unmarshal(raw, &ids) != nil {
					t.Fatalf("%s: attachment_ids", tc.ID)
				}
				body.AttachmentIDs = Present(ids)
			}
			if raw, ok := corpus.resolveArg(t, tc, "anonymize"); ok {
				var value bool
				if json.Unmarshal(raw, &value) != nil {
					t.Fatalf("%s: anonymize", tc.ID)
				}
				body.Anonymize = Present(value)
			}
			if raw, ok := corpus.resolveArg(t, tc, "dictionary"); ok {
				var value PIIDictionary
				if json.Unmarshal(raw, &value) != nil {
					t.Fatalf("%s: dictionary", tc.ID)
				}
				body.Dictionary = Present(value)
			}
			request := SendChatMessageParams{ChatID: corpus.argString(t, tc, "chat_id"), Body: body}
			if raw, ok := corpus.resolveArg(t, tc, "idempotency_key"); ok {
				var value string
				if json.Unmarshal(raw, &value) != nil {
					t.Fatalf("%s: idempotency_key", tc.ID)
				}
				request.IdempotencyKey = Present(value)
			}
			out, err := c.SendChatMessage(ctx, request)
			return out, nil, err
		case "recoverChatDictionary":
			request := RecoverChatDictionaryParams{ChatID: corpus.argString(t, tc, "chat_id")}
			if raw, ok := corpus.resolveArg(t, tc, "turn_id"); ok {
				var value string
				if json.Unmarshal(raw, &value) != nil {
					t.Fatalf("%s: turn_id", tc.ID)
				}
				request.TurnID = Present(value)
			}
			out, err := c.RecoverChatDictionary(ctx, request)
			if err != nil {
				return nil, nil, err
			}
			if out.Chat != nil {
				return *out.Chat, nil, nil
			}
			if out.Turn != nil {
				return *out.Turn, nil, nil
			}
			t.Fatalf("%s: dictionary response carried neither scope", tc.ID)
		case "getCapabilities":
			out, err := c.GetCapabilities(ctx, GetCapabilitiesParams{})
			return out, nil, err
		case "getCapabilitiesLegacy":
			out, err := c.GetCapabilitiesLegacy(ctx, GetCapabilitiesLegacyParams{})
			return out, nil, err
		case "listWorkspaces":
			request := ListWorkspacesParams{}
			if raw, ok := corpus.resolveArg(t, tc, "project_id"); ok {
				var value string
				if json.Unmarshal(raw, &value) != nil {
					t.Fatalf("%s: project_id", tc.ID)
				}
				request.XEnvaiProjectID = Present(value)
			}
			out, err := c.ListWorkspaces(ctx, request)
			return out, nil, err
		}
	case "stream":
		after := int64(0)
		if raw, ok := corpus.resolveArg(t, tc, "after"); ok {
			if json.Unmarshal(raw, &after) != nil {
				t.Fatalf("%s: after", tc.ID)
			}
		}
		chatID := corpus.argString(t, tc, "chat_id")
		var stream *EventStream
		var err error
		if tc.Client.Entry.ID == "streamChatEventsLegacy" {
			stream, err = c.StreamChatEventsLegacy(ctx, StreamChatEventsLegacyParams{ChatID: chatID, After: Present(after)})
		} else {
			stream, err = c.StreamChatEvents(ctx, StreamChatEventsParams{ChatID: chatID, After: Present(after)})
		}
		if err != nil {
			return nil, nil, err
		}
		defer stream.Close()
		var events []Event
		for range tc.Expect.Events {
			event, err := stream.Next()
			if err != nil {
				return nil, events, err
			}
			events = append(events, event)
		}
		return nil, events, nil
	case "waiter":
		interval, timeout := 10*time.Millisecond, 2*time.Second
		if tc.Harness != nil {
			if tc.Harness.PollIntervalMS > 0 {
				interval = time.Duration(tc.Harness.PollIntervalMS) * time.Millisecond
			}
			if tc.Harness.TimeoutMS > 0 {
				timeout = time.Duration(tc.Harness.TimeoutMS) * time.Millisecond
			}
		}
		chatID := corpus.argString(t, tc, "chat_id")
		taskID := corpus.argString(t, tc, "task_id")
		options := PollOptions{Interval: interval, Timeout: timeout}
		if tc.Client.Entry.Mode == "independent" {
			out, err := c.WaitIndependentJob(ctx, chatID, taskID, options)
			return out, nil, err
		}
		var identity DelegatedJobIdentity
		if raw, ok := tc.Client.Arguments["receipt"]; ok {
			if json.Unmarshal(corpus.resolveConstants(t, raw), &identity.Receipt) != nil {
				t.Fatalf("%s: receipt", tc.ID)
			}
		}
		if raw, ok := tc.Client.Arguments["request"]; ok && string(raw) != "null" {
			var request NativeDelegationRequest
			if json.Unmarshal(corpus.resolveConstants(t, raw), &request) != nil {
				t.Fatalf("%s: request", tc.ID)
			}
			identity.Request = &request
		}
		out, err := c.ResumeDelegatedJob(ctx, chatID, taskID, identity, options)
		return out, nil, err
	}
	t.Fatalf("%s: unsupported client entry %+v", tc.ID, tc.Client.Entry)
	return nil, nil, nil
}

func parityAssertWire(t *testing.T, tc parityCase, requests []*parityRecorded) {
	t.Helper()
	wire := tc.Expect.Wire
	if wire == nil {
		return
	}
	if wire.ZeroWire && len(requests) != 0 {
		t.Errorf("%s: expected zero wire, recorded %d requests", tc.ID, len(requests))
	}
	for _, request := range requests {
		if len(wire.AllowedOperations) > 0 && !parityContains(wire.AllowedOperations, request.Operation) {
			t.Errorf("%s: operation %s is not allowed", tc.ID, request.Operation)
		}
		if parityContains(wire.ForbiddenOperations, request.Operation) {
			t.Errorf("%s: forbidden operation %s was sent", tc.ID, request.Operation)
		}
	}
	if wire.MaxTaskReads != nil {
		reads := 0
		for _, request := range requests {
			if request.Operation == "getDetachedTask" {
				reads++
			}
		}
		if reads > *wire.MaxTaskReads {
			t.Errorf("%s: %d task reads exceed the bound %d", tc.ID, reads, *wire.MaxTaskReads)
		}
	}
}

func parityContains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func parityAssertRequest(t *testing.T, tc parityCase, requests []*parityRecorded) {
	t.Helper()
	if tc.Request == nil || len(tc.Request.Assertions) == 0 {
		return
	}
	if len(requests) == 0 {
		t.Fatalf("%s: no request recorded for wire assertions", tc.ID)
	}
	request := requests[len(requests)-1]
	if tc.Request.Method != "" && request.Method != tc.Request.Method {
		t.Errorf("%s: method %s", tc.ID, request.Method)
	}
	if tc.Request.Path != "" && request.Path != tc.Request.Path {
		t.Errorf("%s: path %s", tc.ID, request.Path)
	}
	for _, assertion := range tc.Request.Assertions {
		switch assertion.Kind {
		case "header_present":
			if request.Header.Get(assertion.Name) == "" {
				t.Errorf("%s: header %s missing", tc.ID, assertion.Name)
			}
		case "header_absent":
			if request.Header.Get(assertion.Name) != "" {
				t.Errorf("%s: header %s present", tc.ID, assertion.Name)
			}
		case "header_equals":
			var want string
			json.Unmarshal(assertion.Value, &want)
			if got := request.Header.Get(assertion.Name); got != want {
				t.Errorf("%s: header %s = %q, want %q", tc.ID, assertion.Name, got, want)
			}
		case "query_present":
			if !request.Query.Has(assertion.Name) {
				t.Errorf("%s: query %s missing", tc.ID, assertion.Name)
			}
		case "query_absent":
			if request.Query.Has(assertion.Name) {
				t.Errorf("%s: query %s present", tc.ID, assertion.Name)
			}
		case "query_equals":
			var want string
			json.Unmarshal(assertion.Value, &want)
			if got := request.Query.Get(assertion.Name); got != want {
				t.Errorf("%s: query %s = %q, want %q", tc.ID, assertion.Name, got, want)
			}
		case "multipart_part_present":
			if len(request.Parts[assertion.Name]) == 0 && len(request.Files[assertion.Name]) == 0 {
				t.Errorf("%s: multipart part %s missing", tc.ID, assertion.Name)
			}
		case "multipart_part_absent":
			if len(request.Parts[assertion.Name]) != 0 || len(request.Files[assertion.Name]) != 0 {
				t.Errorf("%s: multipart part %s present", tc.ID, assertion.Name)
			}
		case "multipart_part_equals":
			var want string
			json.Unmarshal(assertion.Value, &want)
			values := request.Parts[assertion.Name]
			if len(values) != 1 || values[0] != want {
				t.Errorf("%s: multipart part %s = %v, want %q", tc.ID, assertion.Name, values, want)
			}
		case "json_field_present", "json_field_absent", "json_field_equals":
			var body any
			if json.Unmarshal(request.Body, &body) != nil {
				t.Errorf("%s: request body is not JSON", tc.ID)
				continue
			}
			value, present := parityPointer(body, assertion.Pointer)
			switch assertion.Kind {
			case "json_field_present":
				if !present {
					t.Errorf("%s: json field %s missing", tc.ID, assertion.Pointer)
				}
			case "json_field_absent":
				if present {
					t.Errorf("%s: json field %s present", tc.ID, assertion.Pointer)
				}
			case "json_field_equals":
				var want any
				json.Unmarshal(assertion.Value, &want)
				if !present || !parityEqual(value, want) {
					t.Errorf("%s: json field %s = %v, want %v", tc.ID, assertion.Pointer, value, want)
				}
			}
		default:
			t.Errorf("%s: unsupported assertion kind %s", tc.ID, assertion.Kind)
		}
	}
}

func parityPointer(document any, pointer string) (any, bool) {
	current := document
	for _, segment := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[segment]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func parityEqual(got, want any) bool {
	left, _ := json.Marshal(got)
	right, _ := json.Marshal(want)
	return bytes.Equal(left, right)
}

func parityAssertError(t *testing.T, tc parityCase, err error, requests []*parityRecorded) {
	t.Helper()
	want := tc.Expect.Error
	if want == nil {
		t.Fatalf("%s: error expectation missing", tc.ID)
	}
	if err == nil {
		t.Fatalf("%s: expected %s error", tc.ID, want.Category)
	}
	category, detail := parityClassify(err)
	if category != want.Category {
		t.Fatalf("%s: error category %s (%v), want %s", tc.ID, category, err, want.Category)
	}
	if want.MustNotSendRequest && len(requests) != 0 {
		t.Errorf("%s: local refusal sent %d requests", tc.ID, len(requests))
	}
	if want.HTTPStatus != 0 && detail.status != want.HTTPStatus {
		t.Errorf("%s: http status %d, want %d", tc.ID, detail.status, want.HTTPStatus)
	}
	if want.ErrorType != "" && detail.errorType != want.ErrorType {
		t.Errorf("%s: error type %q, want %q", tc.ID, detail.errorType, want.ErrorType)
	}
	if want.ErrorCode != "" && detail.errorCode != want.ErrorCode {
		t.Errorf("%s: error code %q, want %q", tc.ID, detail.errorCode, want.ErrorCode)
	}
	if want.Reason != "" && detail.reason != want.Reason {
		t.Errorf("%s: reason %q, want %q", tc.ID, detail.reason, want.Reason)
	}
	if want.OutcomeUnknown && category != "timeout" && category != "cancelled" {
		t.Errorf("%s: outcome_unknown requires timeout or cancelled, got %s", tc.ID, category)
	}
	if want.ClassificationDerivedFrom == "http_status" {
		// The classification comes from the HTTP status alone, so no returned
		// field of the answer may reach the caller.
		for _, field := range []string{"error.type", "error.code", "error.message", "error.details"} {
			if value := detail.surfaced(field); value != "" {
				t.Errorf("%s: %s must not be surfaced, got %q", tc.ID, field, value)
			}
		}
	}
	for _, field := range want.MustNotSurface {
		if value := detail.surfaced(field); value != "" {
			t.Errorf("%s: %s must not be surfaced, got %q", tc.ID, field, value)
		}
	}
}

type parityErrorDetail struct {
	status    int
	errorType string
	errorCode string
	message   string
	details   string
	reason    string
}

// surfaced returns the value of a response field that reached the caller.
func (d parityErrorDetail) surfaced(field string) string {
	switch field {
	case "error.type":
		return d.errorType
	case "error.code":
		return d.errorCode
	case "error.message":
		return d.message
	case "error.details":
		return d.details
	}
	return ""
}

func parityClassify(err error) (string, parityErrorDetail) {
	detail := parityErrorDetail{}
	var api *APIError
	var compatibility *CompatibilityError
	var protocol *ProtocolError
	var local *LocalUnsupportedError
	switch {
	case errors.Is(err, ErrAPIKeyManagementUnsupported):
		return "local_unsupported", detail
	case errors.As(err, &local):
		detail.reason = local.Reason
		return "local_unsupported", detail
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", detail
	case errors.Is(err, context.Canceled):
		return "cancelled", detail
	case errors.As(err, &api) && !errors.As(err, &compatibility) && !errors.As(err, &protocol):
		detail.status, detail.errorType, detail.errorCode = api.Status, api.Type, api.Code
		detail.message, detail.details = api.Message, string(api.Details)
		return "api", detail
	case errors.As(err, &compatibility):
		detail.reason = compatibility.Reason
		return "compatibility", detail
	case errors.As(err, &protocol):
		detail.reason = protocol.Reason
		return "protocol", detail
	}
	return "unknown", detail
}

func parityAssertResult(t *testing.T, tc parityCase, value any, requests []*parityRecorded) {
	t.Helper()
	if len(tc.Expect.Match) == 0 && len(tc.Expect.Present) == 0 && len(tc.Expect.Absent) == 0 && len(tc.Expect.ResponseHeaders) == 0 {
		return
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("%s: result is not encodable: %v", tc.ID, err)
	}
	var document any
	if json.Unmarshal(encoded, &document) != nil {
		t.Fatalf("%s: result is not JSON", tc.ID)
	}
	for _, match := range tc.Expect.Match {
		got, present := parityPath(document, match.Path)
		var want any
		json.Unmarshal(match.Equals, &want)
		if !present || !parityEqual(got, want) {
			t.Errorf("%s: result %s = %v (present=%v), want %v", tc.ID, match.Path, got, present, want)
		}
	}
	for _, path := range tc.Expect.Present {
		if _, present := parityPath(document, path); !present {
			t.Errorf("%s: result %s must be present", tc.ID, path)
		}
	}
	for _, path := range tc.Expect.Absent {
		if value, present := parityPath(document, path); present {
			t.Errorf("%s: result %s must be absent, got %v", tc.ID, path, value)
		}
	}
	if len(tc.Expect.ResponseHeaders) > 0 {
		if len(requests) == 0 {
			t.Fatalf("%s: no response recorded", tc.ID)
		}
		response := requests[len(requests)-1]
		for _, header := range tc.Expect.ResponseHeaders {
			if got := response.ResponseHeader.Get(header.Name); got != header.Equals {
				t.Errorf("%s: response header %s = %q, want %q", tc.ID, header.Name, got, header.Equals)
			}
		}
	}
}

func parityPath(document any, path string) (any, bool) {
	current := document
	for _, segment := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[segment]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func parityAssertEvents(t *testing.T, tc parityCase, events []Event) {
	t.Helper()
	if len(tc.Expect.Events) == 0 {
		return
	}
	if len(events) != len(tc.Expect.Events) {
		t.Fatalf("%s: decoded %d events, want %d", tc.ID, len(events), len(tc.Expect.Events))
	}
	for i, want := range tc.Expect.Events {
		event := events[i]
		if want.Index != i {
			t.Errorf("%s: event %d index %d", tc.ID, i, want.Index)
		}
		typed := event.Typed()
		if typed != want.Typed {
			t.Errorf("%s: event %d typed=%v, want %v", tc.ID, i, typed, want.Typed)
		}
		payload, err := event.TypedPayload()
		if err != nil {
			t.Fatalf("%s: event %d typed payload: %v", tc.ID, i, err)
		}
		if _, raw := payload.(json.RawMessage); raw == want.Typed {
			t.Errorf("%s: event %d payload shape does not match typed=%v", tc.ID, i, want.Typed)
		}
		var raw map[string]any
		if json.Unmarshal(event.Raw, &raw) != nil {
			t.Fatalf("%s: event %d raw is not JSON", tc.ID, i)
		}
		for _, match := range want.Match {
			got, present := parityPath(raw, match.Path)
			var expected any
			json.Unmarshal(match.Equals, &expected)
			if !present || !parityEqual(got, expected) {
				t.Errorf("%s: event %d %s = %v (present=%v), want %v", tc.ID, i, match.Path, got, present, expected)
			}
		}
		data, _ := raw["data"].(map[string]any)
		if event.Type != raw["type"] {
			t.Fatalf("%s: event %d decoded type %q", tc.ID, i, event.Type)
		}
		if want.Inner == nil {
			if raw["type"] == "agent.artifact.mutation" {
				parityAssertMutation(t, payload, data)
			} else if !want.Typed {
				unknown, ok := payload.(json.RawMessage)
				if !ok || !bytes.Equal(unknown, event.Data) || !parityEqual(unknown, data) {
					t.Fatalf("%s: unknown event data lost", tc.ID)
				}
			}
			continue
		}
		wrapper, ok := event.TaskEvent()
		if !ok {
			t.Fatalf("%s: event %d is not a task.event wrapper", tc.ID, i)
		}
		outer, ok := payload.(ATPTaskEvent)
		if !ok || outer.TaskID != data["task_id"] || outer.OriginTurnID != data["origin_turn_id"] || outer.EventType != data["event_type"] ||
			wrapper.TaskID != outer.TaskID || wrapper.OriginTurnID != outer.OriginTurnID || wrapper.EventType != outer.EventType || !parityEqual(outer.EventPayload, data["event_payload"]) {
			t.Fatalf("%s: decoded wrapper mismatch: %T %+v, %+v", tc.ID, payload, payload, wrapper)
		}
		inner, err := wrapper.Inner()
		if err != nil {
			t.Fatalf("%s: event %d inner payload: %v", tc.ID, i, err)
		}
		if string(want.Inner) == "null" {
			unknown, ok := inner.Payload.(json.RawMessage)
			if inner.Typed || inner.Type != outer.EventType || !ok || !bytes.Equal(unknown, wrapper.EventPayload) || !parityEqual(unknown, data["event_payload"]) {
				t.Errorf("%s: event %d inner type %s must stay unknown", tc.ID, i, inner.Type)
			}
			continue
		}
		var expectedType string
		json.Unmarshal(want.Inner, &expectedType)
		if !inner.Typed || inner.Type != expectedType {
			t.Errorf("%s: event %d inner typed event %s (typed=%v), want %s", tc.ID, i, inner.Type, inner.Typed, expectedType)
		}
		fields, _ := data["event_payload"].(map[string]any)
		parityAssertMutation(t, inner.Payload, fields)
	}
}

func parityAssertMutation(t *testing.T, payload any, fields map[string]any) {
	t.Helper()
	mutation, ok := payload.(ATPAgentArtifactMutation)
	if !ok || mutation.Operation != fields["operation"] || mutation.Path != fields["path"] || mutation.ArtifactID != fields["artifact_id"] {
		t.Fatalf("decoded mutation %T %+v, want ATPAgentArtifactMutation matching %v", payload, payload, fields)
	}
}

func tctx() context.Context { return context.Background() }
