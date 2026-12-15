package envai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func jobCapabilities(features ...string) string {
	return fmt.Sprintf(`{"protocol_version":3,"contract_version":3,"supported_contract_versions":[2,3],"legacy_v2_mode":"historical_reads_replay_only","families":[],"event_types":[],"tool_kinds":[],"features":[%s]}`, strings.Join(features, ","))
}

func jobClient(t *testing.T, capabilities string, handler http.HandlerFunc) *Client {
	t.Helper()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			if r.Method != http.MethodGet {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, capabilities)
			return
		}
		handler(w, r)
	})
	c.config.NativeTasks = true
	return c
}

func TestIndependentWaiterNegotiatesOnlyIndependentJobs(t *testing.T) {
	for _, tc := range []struct {
		name     string
		features string
		wantRead bool
	}{
		{name: "independent_only", features: `"independent_jobs"`, wantRead: true},
		{name: "detached_only", features: `"detached_background"`},
		{name: "both", features: `"detached_background","independent_jobs"`, wantRead: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reads atomic.Int32
			c := jobClient(t, jobCapabilities(strings.Split(tc.features, ",")...), func(w http.ResponseWriter, r *http.Request) {
				reads.Add(1)
				fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"completed"}`)
			})
			task, err := c.WaitIndependentJob(context.Background(), "chat", "task", PollOptions{Interval: time.Millisecond, Timeout: time.Second})
			if tc.wantRead {
				if err != nil || task.Status != TaskCompleted || reads.Load() != 1 {
					t.Fatalf("independent read failed: %+v %v reads=%d", task, err, reads.Load())
				}
				return
			}
			var compatibility *CompatibilityError
			if !errors.As(err, &compatibility) || compatibility.Reason != "server does not advertise independent_jobs" || reads.Load() != 0 {
				t.Fatalf("want capability refusal before any read, got %v reads=%d", err, reads.Load())
			}
		})
	}
}

func TestIndependentCallerSafeguardsRemain(t *testing.T) {
	// The generic task read keeps the detached_background gate and the
	// post-response independent_jobs safeguard for an empty origin.
	var reads atomic.Int32
	c := jobClient(t, jobCapabilities(`"independent_jobs"`), func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"completed"}`)
	})
	if _, err := c.GetTask(context.Background(), "chat", "task"); err == nil || reads.Load() != 0 {
		t.Fatalf("generic task read must still require detached_background: %v reads=%d", err, reads.Load())
	}
	reads.Store(0)
	c = jobClient(t, jobCapabilities(`"detached_background"`), func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"completed"}`)
	})
	if _, err := c.GetTask(context.Background(), "chat", "task"); err == nil || reads.Load() != 1 {
		t.Fatalf("empty origin must still require independent_jobs: %v reads=%d", err, reads.Load())
	}
}

func TestIndependentWaiterStopsWithoutRemoteCancellation(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	c := jobClient(t, jobCapabilities(`"independent_jobs"`), func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		methods = append(methods, r.Method+" "+r.URL.Path)
		mu.Unlock()
		fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"running"}`)
	})
	_, err := c.WaitIndependentJob(context.Background(), "chat", "task", PollOptions{Interval: time.Millisecond, Timeout: 20 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline, got %v", err)
	}
	mu.Lock()
	observed := append([]string(nil), methods...)
	mu.Unlock()
	for _, method := range observed {
		if strings.HasPrefix(method, "POST") || strings.Contains(method, "/cancel") {
			t.Fatalf("waiter mutated: %v", observed)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = c.WaitIndependentJob(ctx, "chat", "task", PollOptions{Interval: time.Millisecond, Timeout: time.Second})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want cancellation, got %v", err)
	}
}

func TestIndependentWaiterRejectsInvalidSnapshots(t *testing.T) {
	for _, tc := range []struct {
		name   string
		body   string
		reason string
	}{
		{name: "task", body: `{"task_id":"other","origin_turn_id":"","target_chat_id":"chat","status":"completed"}`, reason: "independent job snapshot changed execution identity"},
		{name: "target", body: `{"task_id":"task","origin_turn_id":"","target_chat_id":"other","status":"completed"}`, reason: "independent job snapshot changed execution identity"},
		{name: "target_omitted", body: `{"task_id":"task","origin_turn_id":"","status":"completed"}`, reason: "independent job snapshot changed execution identity"},
		{name: "origin_present", body: `{"task_id":"task","origin_turn_id":"origin","target_chat_id":"chat","status":"completed"}`, reason: "independent job snapshot changed execution identity"},
		{name: "origin_omitted", body: `{"task_id":"task","target_chat_id":"chat","status":"completed"}`, reason: "origin_turn_id must be present and empty"},
		{name: "status", body: `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"blocked"}`, reason: "unknown task status"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reads atomic.Int32
			c := jobClient(t, jobCapabilities(`"independent_jobs"`), func(w http.ResponseWriter, r *http.Request) {
				reads.Add(1)
				fmt.Fprint(w, tc.body)
			})
			_, err := c.WaitIndependentJob(context.Background(), "chat", "task", PollOptions{Interval: time.Millisecond, Timeout: time.Second})
			var protocol *ProtocolError
			if !errors.As(err, &protocol) || protocol.Reason != tc.reason || reads.Load() != 1 {
				t.Fatalf("want %q after one read, got %v reads=%d", tc.reason, err, reads.Load())
			}
		})
	}
}

func TestDelegatedResumeIdentityRules(t *testing.T) {
	receipt := NativeDelegationReceipt{TaskID: "task", TargetChatID: "target", TurnID: "turn"}
	request := &NativeDelegationRequest{OriginTurnID: "origin"}
	for _, tc := range []struct {
		name    string
		body    string
		request *NativeDelegationRequest
		wantErr string
	}{
		{name: "task_mismatch", body: `{"task_id":"other","origin_turn_id":"origin","target_chat_id":"target","status":"completed"}`, request: request, wantErr: "task snapshot changed delegated job identity"},
		{name: "target_match", body: `{"task_id":"task","origin_turn_id":"origin","target_chat_id":"target","status":"completed"}`, request: request},
		{name: "target_omitted", body: `{"task_id":"task","origin_turn_id":"origin","status":"completed"}`, request: request},
		{name: "target_conflict", body: `{"task_id":"task","origin_turn_id":"origin","target_chat_id":"other","status":"completed"}`, request: request, wantErr: "task snapshot changed delegated job identity"},
		{name: "origin_mismatch", body: `{"task_id":"task","origin_turn_id":"other","target_chat_id":"target","status":"completed"}`, request: request, wantErr: "task snapshot changed delegated job identity"},
		{name: "receipt_empty_origin", body: `{"task_id":"task","origin_turn_id":"","target_chat_id":"target","status":"completed"}`, wantErr: "task snapshot changed delegated job identity"},
		{name: "receipt_missing_origin", body: `{"task_id":"task","target_chat_id":"target","status":"completed"}`, wantErr: "task snapshot changed delegated job identity"},
		{name: "receipt_target_omitted", body: `{"task_id":"task","origin_turn_id":"other","status":"completed"}`},
		{name: "receipt_target_conflict", body: `{"task_id":"task","origin_turn_id":"other","target_chat_id":"wrong","status":"completed"}`, wantErr: "task snapshot changed delegated job identity"},
		{name: "resume_without_request", body: `{"task_id":"task","origin_turn_id":"other","target_chat_id":"target","status":"completed"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reads atomic.Int32
			c := jobClient(t, jobCapabilities(`"cross_team_delegation","delegated_job_lifecycle"`), func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/chats/origin-chat/tasks/task") {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				reads.Add(1)
				fmt.Fprint(w, tc.body)
			})
			task, err := c.ResumeDelegatedJob(context.Background(), "origin-chat", "task", DelegatedJobIdentity{Receipt: receipt, Request: tc.request}, PollOptions{Interval: time.Millisecond, Timeout: time.Second})
			if reads.Load() != 1 || (tc.wantErr != "" && task != (NativeTask{})) {
				t.Fatalf("reads=%d task=%+v", reads.Load(), task)
			}
			if tc.wantErr == "" {
				if err != nil || task.Status != TaskCompleted || (tc.request == nil && task.OriginTurnID != "other") {
					t.Fatalf("want completed snapshot, got %+v %v", task, err)
				}
				return
			}
			var protocol *ProtocolError
			if !errors.As(err, &protocol) || protocol.Reason != tc.wantErr {
				t.Fatalf("want %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestDelegatedResumeRefusesIncompleteIdentity(t *testing.T) {
	c := jobClient(t, jobCapabilities(`"cross_team_delegation","delegated_job_lifecycle"`), func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request may be sent for an incomplete identity")
	})
	options := PollOptions{Interval: time.Millisecond, Timeout: time.Second}
	if _, err := c.ResumeDelegatedJob(context.Background(), "chat", "task", DelegatedJobIdentity{}, options); err == nil {
		t.Fatal("empty receipt accepted")
	}
	if _, err := c.ResumeDelegatedJob(context.Background(), "chat", "task", DelegatedJobIdentity{Receipt: NativeDelegationReceipt{TaskID: "other", TargetChatID: "target"}}, options); err == nil {
		t.Fatal("mismatched receipt accepted")
	}
	if _, err := c.ResumeDelegatedJob(context.Background(), "", "task", DelegatedJobIdentity{Receipt: NativeDelegationReceipt{TaskID: "task", TargetChatID: "target"}}, options); err == nil {
		t.Fatal("missing chat accepted")
	}
}

func TestDelegatedWaitTaskRemainsCompatible(t *testing.T) {
	c := jobClient(t, jobCapabilities(`"detached_background","delegated_job_lifecycle"`), func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"origin","status":"completed"}`)
	})
	task, err := c.WaitTask(context.Background(), "chat", "task", time.Millisecond)
	if err != nil || task.Status != TaskCompleted {
		t.Fatalf("delegated WaitTask changed: %+v %v", task, err)
	}
}

func TestTypedAttachmentModeAndFileHelper(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mode    Optional[AttachmentMode]
		want    string
		wantErr bool
	}{
		{name: "omitted", mode: Optional[AttachmentMode]{}},
		{name: "native", mode: Present(AttachmentModeNative), want: "native"},
		{name: "protected_text", mode: Present(AttachmentModeProtectedText), want: "protected_text"},
		{name: "null", mode: Null[AttachmentMode](), wantErr: true},
		{name: "unknown", mode: Present(AttachmentMode("ocr_text")), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var parts []string
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/capabilities") {
					fmt.Fprint(w, strings.Replace(testCapabilities, `"features":[]`, `"features":["chat_attachments","chat_attachment_originals","chat_attachment_protected_text"]`, 1))
					return
				}
				if err := r.ParseMultipartForm(4096); err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				parts = r.MultipartForm.Value["mode"]
				mu.Unlock()
				if len(r.MultipartForm.File["file"]) != 1 {
					t.Error("file part missing")
				}
				data := strings.TrimSpace(string(attachmentFixture(t, "ready")))
				if modes := r.MultipartForm.Value["mode"]; len(modes) == 1 && modes[0] == "protected_text" {
					data = strings.TrimSuffix(data, "}") + `,"mode":"protected_text"}`
				}
				fmt.Fprint(w, `{"data":`+data+`}`)
			})
			path := filepath.Join(t.TempDir(), "note.txt")
			if err := os.WriteFile(path, []byte("synthetic"), 0o600); err != nil {
				t.Fatal(err)
			}
			attachment, err := c.UploadAttachmentFileWithMode(context.Background(), "w", "c", path, "upload", "text/plain", tc.mode)
			mu.Lock()
			observed := append([]string(nil), parts...)
			mu.Unlock()
			if tc.wantErr {
				if err == nil || len(observed) != 0 {
					t.Fatalf("invalid mode must fail before the request: %v parts=%v", err, observed)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "protected_text" {
				if !attachment.Mode.Set || attachment.Mode.Value != AttachmentModeProtectedText {
					t.Fatalf("protected response must echo mode: %+v", attachment.Mode)
				}
			} else if attachment.Mode.Set {
				t.Fatalf("native response must not carry mode: %+v", attachment.Mode)
			}
			switch {
			case tc.want == "":
				if len(observed) != 0 {
					t.Fatalf("implicit default must send no mode part: %v", observed)
				}
			default:
				if len(observed) != 1 || observed[0] != tc.want {
					t.Fatalf("mode part %v, want %q", observed, tc.want)
				}
			}
		})
	}
	// The existing helper keeps its implicit default.
	var mu sync.Mutex
	var parts []string
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			fmt.Fprint(w, strings.Replace(testCapabilities, `"features":[]`, `"features":["chat_attachments","chat_attachment_originals"]`, 1))
			return
		}
		if err := r.ParseMultipartForm(4096); err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		parts = r.MultipartForm.Value["mode"]
		mu.Unlock()
		fmt.Fprint(w, `{"data":`+string(attachmentFixture(t, "ready"))+`}`)
	})
	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.UploadAttachmentFile(context.Background(), "w", "c", path, "upload", "text/plain"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(parts) != 0 {
		t.Fatalf("existing helper must not send a mode part: %v", parts)
	}
}

func TestTypedResponseModeIsOptionalAndTyped(t *testing.T) {
	var attachment ChatAttachment
	body := `{"attachment_id":"a","workspace_id":"w","chat_id":"c","original_name":"notes.pdf","mime_type":"application/pdf","byte_size":1,"lifecycle":"ready","revision":1,"conversion":{"status":"completed","error_code":null,"retryable":false,"recoverable":false,"next_retry_at":null},"derived":null,"expires_at":"2026-01-01T00:00:00Z","attached_at":null,"usage_cost":{"status":"pending","basis":"none","scope_status":"open","revision":0,"as_of":"2026-01-01T00:00:00Z","invocation_count":0,"pending_invocation_count":0,"totals":null,"priced_subtotals":[]},"mode":"protected_text"}`
	if err := json.Unmarshal([]byte(body), &attachment); err != nil {
		t.Fatal(err)
	}
	if !attachment.Mode.Set || attachment.Mode.Value != AttachmentModeProtectedText {
		t.Fatalf("typed response mode not decoded: %+v", attachment.Mode)
	}
	encoded, err := json.Marshal(attachment)
	if err != nil || !strings.Contains(string(encoded), `"mode":"protected_text"`) {
		t.Fatalf("typed mode not re-encoded: %s %v", encoded, err)
	}
	var native ChatAttachment
	if err = json.Unmarshal([]byte(strings.Replace(body, `,"mode":"protected_text"`, "", 1)), &native); err != nil {
		t.Fatal(err)
	}
	if native.Mode.Set {
		t.Fatalf("native response must omit mode: %+v", native.Mode)
	}
}

func TestTaskEventInnerTypedAndUnknown(t *testing.T) {
	const envelope = `{"v":3,"id":"evt_01j5abcdefghjkmnpqrstvwxy1","seq":1,"ts":"2026-01-01T00:00:00Z","chat_id":"cht_01j5abcdefghjkmnpqrstvwxyz","turn_id":null,"agent":{"instance_id":"ag_01j5abcdefghjkmnpqrstvwxyz","name":"orchestrator","role":"orchestrator","parent_id":null},"type":"task.event","data":%s}`
	known, err := DecodeEvent([]byte(fmt.Sprintf(envelope, `{"task_id":"task","origin_turn_id":"origin","event_type":"agent.artifact.mutation","event_payload":{"artifact_id":"art_1","path":"/artifact/report.md","operation":"updated"}}`)))
	if err != nil || !known.Typed() {
		t.Fatalf("task.event must decode as typed: %v", err)
	}
	wrapper, ok := known.TaskEvent()
	if !ok || wrapper.TaskID != "task" || wrapper.OriginTurnID != "origin" {
		t.Fatalf("outer identity lost: %+v %v", wrapper, ok)
	}
	inner, err := wrapper.Inner()
	if err != nil || !inner.Typed || inner.Type != "agent.artifact.mutation" {
		t.Fatalf("inner typed event lost: %+v %v", inner, err)
	}
	mutation, ok := inner.Payload.(ATPAgentArtifactMutation)
	if !ok || mutation.Operation != "updated" || mutation.ArtifactID != "art_1" {
		t.Fatalf("typed inner payload: %+v", inner.Payload)
	}
	unknown, err := DecodeEvent([]byte(fmt.Sprintf(envelope, `{"task_id":"task","origin_turn_id":"origin","event_type":"agent.future.inner","event_payload":{"x":1}}`)))
	if err != nil || !unknown.Typed() {
		t.Fatalf("unknown inner type must keep the outer typed event: %v", err)
	}
	wrapper, _ = unknown.TaskEvent()
	inner, err = wrapper.Inner()
	if err != nil || inner.Typed || inner.Type != "agent.future.inner" {
		t.Fatalf("unknown inner type must stay untyped: %+v %v", inner, err)
	}
	payload, ok := inner.Payload.(json.RawMessage)
	if !ok || string(payload) != `{"x":1}` {
		t.Fatalf("unknown inner payload must be preserved verbatim: %v", inner.Payload)
	}
	if _, err = DecodeEvent([]byte(fmt.Sprintf(envelope, `{"task_id":"task","origin_turn_id":"origin","event_type":"agent.artifact.mutation","event_payload":{"artifact_id":"art_1","path":"relative","operation":"updated"}}`))); err != nil {
		t.Fatal(err)
	}
	invalid, _ := DecodeEvent([]byte(fmt.Sprintf(envelope, `{"task_id":"task","origin_turn_id":"origin","event_type":"agent.artifact.mutation","event_payload":{"artifact_id":"art_1","path":"relative","operation":"updated"}}`)))
	wrapper, _ = invalid.TaskEvent()
	if _, err = wrapper.Inner(); err == nil {
		t.Fatal("schema invalid inner payload accepted")
	}
}

func TestJobWaiterBoundsAndMalformedSnapshots(t *testing.T) {
	options := PollOptions{Interval: time.Millisecond, Timeout: time.Second}
	receipt := NativeDelegationReceipt{TaskID: "task", TargetChatID: "target"}
	c := jobClient(t, jobCapabilities(`"independent_jobs","delegated_job_lifecycle"`), func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"completed","output":""}`)
	})
	if _, err := c.WaitIndependentJob(context.Background(), "", "task", options); err == nil {
		t.Fatal("missing execution chat accepted")
	}
	if _, err := c.WaitIndependentJob(context.Background(), "chat", "", options); err == nil {
		t.Fatal("missing task accepted")
	}
	if _, err := c.WaitIndependentJob(context.Background(), "chat", "task", PollOptions{}); err == nil {
		t.Fatal("invalid bounds accepted")
	}
	if _, err := c.ResumeDelegatedJob(context.Background(), "chat", "task", DelegatedJobIdentity{Receipt: receipt}, PollOptions{}); err == nil {
		t.Fatal("invalid bounds accepted")
	}
	// A terminal snapshot that passes the identity rules but violates the
	// contract schema is still rejected.
	if _, err := c.WaitIndependentJob(context.Background(), "chat", "task", options); err == nil {
		t.Fatal("schema invalid snapshot accepted")
	}
	if _, err := c.ResumeDelegatedJob(context.Background(), "chat", "task", DelegatedJobIdentity{Receipt: receipt}, options); err == nil {
		t.Fatal("schema invalid delegated snapshot accepted")
	}

	for _, body := range []string{`not json`, `null`, `[]`} {
		c = jobClient(t, jobCapabilities(`"independent_jobs","delegated_job_lifecycle"`), func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, body)
		})
		if _, err := c.WaitIndependentJob(context.Background(), "chat", "task", options); err == nil {
			t.Fatalf("malformed snapshot %q accepted", body)
		}
		if _, err := c.ResumeDelegatedJob(context.Background(), "chat", "task", DelegatedJobIdentity{Receipt: receipt}, options); err == nil {
			t.Fatalf("malformed delegated snapshot %q accepted", body)
		}
	}

	// A running snapshot is schema checked before the next poll.
	c = jobClient(t, jobCapabilities(`"independent_jobs"`), func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"running","output":""}`)
	})
	if _, err := c.WaitIndependentJob(context.Background(), "chat", "task", options); err == nil {
		t.Fatal("schema invalid running snapshot accepted")
	}

	// The read honors the configured response limit.
	c = jobClient(t, jobCapabilities(`"independent_jobs"`), func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"completed","output":"`+strings.Repeat("x", 64)+`"}`)
	})
	c.config.MaxResponseBytes = 16
	if _, err := c.WaitIndependentJob(context.Background(), "chat", "task", options); err == nil {
		t.Fatal("oversized snapshot accepted")
	}
}

func TestAttachmentUploadPartsRequireANamedFile(t *testing.T) {
	if _, err := (AttachmentUpload{}).Parts(); err == nil {
		t.Fatal("unnamed file part accepted")
	}
	if _, err := (AttachmentUpload{File: MultipartPart{Name: "file", Filename: "a.txt"}, Mode: Present(AttachmentMode(""))}).Parts(); err == nil {
		t.Fatal("empty mode accepted")
	}
	// A file part that would duplicate the mode part is refused as well.
	if _, err := (AttachmentUpload{File: MultipartPart{Name: "mode", Filename: "a.txt"}, Mode: Present(AttachmentModeNative)}).Parts(); err == nil {
		t.Fatal("duplicate mode part accepted")
	}
	if _, err := (AttachmentUpload{File: MultipartPart{Name: "mode", Filename: "a.txt"}}).Parts(); err == nil {
		t.Fatal("file part shadowing the mode field accepted")
	}
}

// roundTripFunc is a transport that deliberately ignores the request context.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(status int, body string) *http.Response {
	header := http.Header{}
	header.Set("Content-Type", "application/json")
	header.Set(ContractHeader, "3")
	header.Set("X-Envai-Extensions", "native-tasks-v1")
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    nil,
	}
}

type lateJobBody struct {
	io.ReadCloser
	stop func()
}

func (b *lateJobBody) Read(p []byte) (int, error) {
	if b.stop != nil {
		b.stop()
		b.stop = nil
	}
	return b.ReadCloser.Read(p)
}

// Return responses even after the request context stops. This tests
// the waiter itself, independently of net/http interrupting a real connection.
func TestJobWaiterOriginalBudget(t *testing.T) {
	for _, mode := range []string{"independent", "delegated"} {
		for _, tc := range []struct {
			name           string
			stopCapability bool
			stop           error
		}{
			{"capability_deadline", true, context.DeadlineExceeded},
			{"capability_cancel", true, context.Canceled},
			{"denied_deadline", true, context.DeadlineExceeded},
			{"denied_cancel", true, context.Canceled},
			{"task_unknown_deadline", false, context.DeadlineExceeded},
			{"task_unknown_cancel", false, context.Canceled},
			{"shared_budget", false, context.DeadlineExceeded},
			{"poll_cancel", false, context.Canceled},
			{"timely_terminal", false, nil},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				const budget = 120 * time.Millisecond
				var original time.Time
				var calls []string
				transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls = append(calls, r.Method+" "+r.URL.Path)
					deadline, ok := r.Context().Deadline()
					if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > budget || r.Context().Err() != nil {
						t.Fatalf("dispatch outside live budget: %v deadline=%v", calls, deadline)
					}
					capability := len(calls) == 1
					if capability {
						original = deadline
					} else if !deadline.Equal(original) {
						t.Fatalf("poll deadline %v, original %v", deadline, original)
					}
					stopRequest := func() {
						if tc.stop == context.Canceled {
							cancel()
						}
						select {
						case <-r.Context().Done():
						case <-time.After(time.Second):
							t.Fatal("request did not stop")
						}
						if r.Context().Err() != tc.stop {
							t.Fatalf("request stopped with %v", r.Context().Err())
						}
					}
					if capability && !tc.stopCapability {
						time.Sleep(budget / 4)
					} else if capability == tc.stopCapability && tc.stop != nil {
						var late *http.Response
						switch {
						case strings.HasPrefix(tc.name, "denied_"):
							late = jsonResponse(200, jobCapabilities())
						case strings.HasPrefix(tc.name, "task_unknown_"):
							late = jsonResponse(404, `{"error":{"code":"task_unknown"}}`)
						default:
							stopRequest()
						}
						if late != nil {
							late.Body = &lateJobBody{late.Body, stopRequest}
							return late, nil
						}
					}
					if capability {
						return jsonResponse(200, jobCapabilities(`"independent_jobs","delegated_job_lifecycle"`)), nil
					}
					origin := ""
					if mode == "delegated" {
						origin = "origin"
					}
					return jsonResponse(200, fmt.Sprintf(`{"task_id":"task","target_chat_id":"chat","origin_turn_id":%q,"status":"completed"}`, origin)), nil
				})
				c, err := New(Config{BaseURL: "http://127.0.0.1:1/api/v1", APIKey: "fixture-key", AllowHTTP: true, NativeTasks: true, HTTPClient: &http.Client{Transport: transport}})
				if err != nil {
					t.Fatal(err)
				}
				options := PollOptions{Interval: time.Millisecond, Timeout: budget}
				var task NativeTask
				if mode == "independent" {
					task, err = c.WaitIndependentJob(ctx, "chat", "task", options)
				} else {
					identity := DelegatedJobIdentity{Receipt: NativeDelegationReceipt{TaskID: "task", TargetChatID: "chat"}}
					task, err = c.ResumeDelegatedJob(ctx, "chat", "task", identity, options)
				}
				want := "GET /api/v1/atp/v3/capabilities"
				if !tc.stopCapability {
					want += ",GET /api/v1/atp/v3/chats/chat/tasks/task"
				}
				if strings.Join(calls, ",") != want || !errors.Is(err, tc.stop) || (tc.stop != nil && task != (NativeTask{})) || (tc.stop == nil && task.Status != TaskCompleted) {
					t.Fatalf("calls=%v task=%+v err=%v, want %s and %v", calls, task, err, want, tc.stop)
				}
			})
		}
	}
}

// A terminal snapshot that arrives after the waiter deadline stays a timeout: the
// deadline owns the outcome, the late snapshot never becomes a terminal result
// and no remote cancellation is sent.
func TestTerminalSnapshotAfterDeadlineStaysTimeout(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			return jsonResponse(http.StatusOK, jobCapabilities(`"independent_jobs"`)), nil
		}
		// The terminal snapshot is written only after the waiter deadline and the
		// transport ignores the request context, so the answer is really received.
		time.Sleep(150 * time.Millisecond)
		return jsonResponse(http.StatusOK, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"completed","output":"final answer"}`), nil
	})
	c, err := New(Config{
		BaseURL:        "http://127.0.0.1:1/api/v1",
		APIKey:         "fixture-key",
		AllowHTTP:      true,
		NativeTasks:    true,
		HTTPClient:     &http.Client{Transport: transport},
		RequestTimeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	task, err := c.WaitIndependentJob(context.Background(), "chat", "task", PollOptions{Interval: time.Millisecond, Timeout: 40 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline, got task=%+v err=%v", task, err)
	}
	if task.Status != "" {
		t.Fatalf("late terminal snapshot must not become an outcome: %+v", task)
	}
	mu.Lock()
	observed := append([]string(nil), seen...)
	mu.Unlock()
	for _, request := range observed {
		if strings.HasPrefix(request, "POST") || strings.Contains(request, "/cancel") {
			t.Fatalf("waiter mutated: %v", observed)
		}
	}

	// The same rule holds for a delegated resume.
	mu.Lock()
	seen = nil
	mu.Unlock()
	delegated := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			return jsonResponse(http.StatusOK, jobCapabilities(`"cross_team_delegation","delegated_job_lifecycle"`)), nil
		}
		time.Sleep(150 * time.Millisecond)
		return jsonResponse(http.StatusOK, `{"task_id":"task","origin_turn_id":"origin","target_chat_id":"target","status":"completed"}`), nil
	})
	c, err = New(Config{
		BaseURL:        "http://127.0.0.1:1/api/v1",
		APIKey:         "fixture-key",
		AllowHTTP:      true,
		NativeTasks:    true,
		HTTPClient:     &http.Client{Transport: delegated},
		RequestTimeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	identity := DelegatedJobIdentity{Receipt: NativeDelegationReceipt{TaskID: "task", TargetChatID: "target"}}
	if _, err = c.ResumeDelegatedJob(context.Background(), "origin-chat", "task", identity, PollOptions{Interval: time.Millisecond, Timeout: 40 * time.Millisecond}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline for a delegated resume, got %v", err)
	}
	mu.Lock()
	observed = append([]string(nil), seen...)
	mu.Unlock()
	for _, request := range observed {
		if strings.HasPrefix(request, "POST") || strings.Contains(request, "/cancel") {
			t.Fatalf("delegated waiter mutated: %v", observed)
		}
	}
}
