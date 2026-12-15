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
	"sync/atomic"
	"testing"
	"time"
)

// securityRemediationAttachmentBody builds a schema-valid ChatAttachment
// payload, optionally with a raw mode fragment inserted before the closing
// brace (for example `,"mode":"protected_text"`).
func securityAttachmentBody(rawMode string) string {
	body := `{"attachment_id":"a","workspace_id":"w","chat_id":"c","original_name":"notes.pdf","mime_type":"application/pdf","byte_size":1,"lifecycle":"ready","revision":1,"conversion":{"status":"completed","error_code":null,"retryable":false,"recoverable":false,"next_retry_at":null},"derived":null,"expires_at":"2026-01-01T00:00:00Z","attached_at":null,"usage_cost":{"status":"pending","basis":"none","scope_status":"open","revision":0,"as_of":"2026-01-01T00:00:00Z","invocation_count":0,"pending_invocation_count":0,"totals":null,"priced_subtotals":[]}}`
	if rawMode == "" {
		return body
	}
	return strings.TrimSuffix(body, "}") + rawMode + "}"
}

func securityRemediationClient(t *testing.T, features string, uploads *atomic.Int32, responseBody string) *Client {
	t.Helper()
	return testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"protocol_version":3,"contract_version":3,"supported_contract_versions":[2,3],"legacy_v2_mode":"historical_reads_replay_only","families":[],"event_types":[],"tool_kinds":[],"features":%s}`, features)
			return
		}
		uploads.Add(1)
		fmt.Fprintf(w, `{"data":%s}`, responseBody)
	})
}

func TestProtectedTextUploadRequiresFeatureAndExactEcho(t *testing.T) {
	const withoutProtected = `["chat_attachments","chat_attachment_originals"]`
	const withProtected = `["chat_attachments","chat_attachment_originals","chat_attachment_protected_text"]`
	parts := func(mode Optional[AttachmentMode]) []MultipartPart {
		p := []MultipartPart{{Name: "file", Filename: "notes.pdf", ContentType: "application/pdf", Data: []byte("synthetic")}}
		if mode.Set {
			p = append(p, MultipartPart{Name: "mode", Data: []byte(mode.Value)})
		}
		return p
	}
	for _, tc := range []struct {
		name        string
		features    string
		mode        Optional[AttachmentMode]
		response    string
		wantErr     string
		wantMode    AttachmentMode
		wantUploads int32
	}{
		{name: "generated_without_feature", features: withoutProtected, mode: Present(AttachmentModeProtectedText), response: securityAttachmentBody(`,"mode":"protected_text"`), wantErr: "chat_attachment_protected_text"},
		{name: "generated_without_echo", features: withProtected, mode: Present(AttachmentModeProtectedText), response: securityAttachmentBody(""), wantErr: "unconfirmed", wantUploads: 1},
		{name: "generated_native_echo", features: withProtected, mode: Present(AttachmentModeProtectedText), response: securityAttachmentBody(`,"mode":"native"`), wantErr: "unconfirmed", wantUploads: 1},
		{name: "generated_variant_echo", features: withProtected, mode: Present(AttachmentModeProtectedText), response: securityAttachmentBody(`,"Mode":"protected_text"`), wantErr: "unconfirmed", wantUploads: 1},
		{name: "generated_exact_echo", features: withProtected, mode: Present(AttachmentModeProtectedText), response: securityAttachmentBody(`,"mode":"protected_text"`), wantMode: AttachmentModeProtectedText, wantUploads: 1},
		{name: "generated_native_without_protected_feature", features: withoutProtected, mode: Present(AttachmentModeNative), response: securityAttachmentBody(""), wantUploads: 1},
		{name: "generated_omitted_without_protected_feature", features: withoutProtected, response: securityAttachmentBody(""), wantUploads: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var uploads atomic.Int32
			c := securityRemediationClient(t, tc.features, &uploads, tc.response)
			got, err := c.UploadChatAttachment(context.Background(), UploadChatAttachmentParams{
				WorkspaceID: "w", ChatID: "c", IdempotencyKey: "idem", Body: parts(tc.mode),
			})
			if uploads.Load() != tc.wantUploads {
				t.Fatalf("uploads=%d want %d err=%v", uploads.Load(), tc.wantUploads, err)
			}
			if tc.wantErr != "" {
				var compat *CompatibilityError
				if !errors.As(err, &compat) || !strings.Contains(compat.Reason, tc.wantErr) {
					t.Fatalf("want compatibility error containing %q, got %v", tc.wantErr, err)
				}
				if got.AttachmentID != "" || got.Mode.Set {
					t.Fatalf("unconfirmed upload must not be usable: %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("want success, got %v", err)
			}
			if tc.wantMode != "" {
				if !got.Mode.Set || got.Mode.Value != tc.wantMode {
					t.Fatalf("mode=%+v want %q", got.Mode, tc.wantMode)
				}
			} else if got.Mode.Set {
				t.Fatalf("native/omitted response must not carry mode: %+v", got.Mode)
			}
		})
	}

	// The public file helper funnels through the same generated operation, so
	// the feature gate and the exact echo must hold there too.
	for _, tc := range []struct {
		name        string
		features    string
		response    string
		wantErr     string
		wantUploads int32
	}{
		{name: "helper_without_feature", features: withoutProtected, response: securityAttachmentBody(`,"mode":"protected_text"`), wantErr: "chat_attachment_protected_text"},
		{name: "helper_without_echo", features: withProtected, response: securityAttachmentBody(""), wantErr: "unconfirmed", wantUploads: 1},
		{name: "helper_exact_echo", features: withProtected, response: securityAttachmentBody(`,"mode":"protected_text"`), wantUploads: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var uploads atomic.Int32
			c := securityRemediationClient(t, tc.features, &uploads, tc.response)
			path := filepath.Join(t.TempDir(), "notes.pdf")
			if err := os.WriteFile(path, []byte("synthetic"), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := c.UploadAttachmentFileWithMode(context.Background(), "w", "c", path, "idem", "application/pdf", Present(AttachmentModeProtectedText))
			if uploads.Load() != tc.wantUploads {
				t.Fatalf("uploads=%d want %d err=%v", uploads.Load(), tc.wantUploads, err)
			}
			if tc.wantErr != "" {
				var compat *CompatibilityError
				if !errors.As(err, &compat) || !strings.Contains(compat.Reason, tc.wantErr) {
					t.Fatalf("want compatibility error containing %q, got %v", tc.wantErr, err)
				}
				if got.AttachmentID != "" || got.Mode.Set {
					t.Fatalf("unconfirmed upload must not be usable: %+v", got)
				}
				return
			}
			if err != nil || !got.Mode.Set || got.Mode.Value != AttachmentModeProtectedText {
				t.Fatalf("want echoed protected upload, got %+v %v", got.Mode, err)
			}
		})
	}
}

func extraIDsClient(t *testing.T, features string, total *atomic.Int32, posts *atomic.Int32, response string, sawBody *atomic.Value) *Client {
	t.Helper()
	return testClient(t, func(w http.ResponseWriter, r *http.Request) {
		total.Add(1)
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"protocol_version":3,"contract_version":3,"supported_contract_versions":[2,3],"legacy_v2_mode":"historical_reads_replay_only","families":[],"event_types":[],"tool_kinds":[],"features":%s}`, features)
			return
		}
		posts.Add(1)
		if sawBody != nil {
			if b, err := io.ReadAll(r.Body); err == nil {
				sawBody.Store(string(b))
			}
		}
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, response)
	})
}

func TestExtraAttachmentIDsDoNotEvadeGatesOrCorrelation(t *testing.T) {
	const allFeatures = `["chat_attachments","chat_attachment_originals","pii_anonymization","chat_attachment_protected_text"]`
	const noResolver = `["chat_attachments","chat_attachment_originals","pii_anonymization"]`
	extraIDs := map[string]json.RawMessage{"attachment_ids": json.RawMessage(`["catt_1"]`)}

	t.Run("extra_ids_require_idempotency_before_any_wire", func(t *testing.T) {
		var total, posts atomic.Int32
		c := extraIDsClient(t, allFeatures, &total, &posts, `{"status":"accepted","turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","attachment_ids":["catt_1"],"anonymize":true}`, nil)
		_, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, Body: ChatMessageRequest{
			Message: "x", Anonymize: Present(true), Extra: extraIDs,
		}})
		if err == nil || !strings.Contains(err.Error(), "Idempotency-Key") {
			t.Fatalf("want idempotency refusal, got %v", err)
		}
		if total.Load() != 0 {
			t.Fatalf("refusal must precede any wire, total=%d posts=%d err=%v", total.Load(), posts.Load(), err)
		}
	})

	t.Run("extra_ids_require_protected_resolver", func(t *testing.T) {
		var total, posts atomic.Int32
		c := extraIDsClient(t, noResolver, &total, &posts, `{"status":"accepted","turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","attachment_ids":["catt_1"],"anonymize":true}`, nil)
		_, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, IdempotencyKey: Present("idem"),
			Body: ChatMessageRequest{Message: "x", Anonymize: Present(true), Extra: extraIDs}})
		var compat *CompatibilityError
		if !errors.As(err, &compat) || compat.Reason != "server does not advertise a protected attachment resolver" {
			t.Fatalf("want resolver refusal, got %v", err)
		}
		if posts.Load() != 0 {
			t.Fatalf("message must not be posted, posts=%d", posts.Load())
		}
	})

	for _, tc := range []struct {
		name     string
		response string
	}{
		{name: "omitted_correlation", response: `{"status":"accepted","turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","anonymize":true}`},
		{name: "different_correlation", response: `{"status":"accepted","turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","attachment_ids":["other"],"anonymize":true}`},
		{name: "variant_correlation", response: `{"status":"accepted","turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","attachment_ids":["other"],"Attachment_IDs":["catt_1"],"anonymize":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var total, posts atomic.Int32
			c := extraIDsClient(t, allFeatures, &total, &posts, tc.response, nil)
			_, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, IdempotencyKey: Present("idem"),
				Body: ChatMessageRequest{Message: "x", Anonymize: Present(true), Extra: extraIDs}})
			var proto *ProtocolError
			if !errors.As(err, &proto) || proto.Reason != "message acceptance omitted or changed attachment IDs" {
				t.Fatalf("want correlation protocol error, got %v", err)
			}
			if posts.Load() != 1 {
				t.Fatalf("exactly one post, no retry: posts=%d", posts.Load())
			}
		})
	}

	t.Run("extra_ids_with_all_gates_and_exact_echo_succeed", func(t *testing.T) {
		var total, posts atomic.Int32
		var saw atomic.Value
		saw.Store("")
		c := extraIDsClient(t, allFeatures, &total, &posts, `{"status":"accepted","turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","attachment_ids":["catt_1"],"anonymize":true}`, &saw)
		accepted, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, IdempotencyKey: Present("idem"),
			Body: ChatMessageRequest{Message: "x", Anonymize: Present(true), Extra: extraIDs}})
		if err != nil || accepted.TurnID != piiTestTurn || posts.Load() != 1 {
			t.Fatalf("extra ids with gates satisfied must succeed: %+v %v posts=%d", accepted, err, posts.Load())
		}
		if !strings.Contains(saw.Load().(string), `"attachment_ids":["catt_1"]`) {
			t.Fatalf("serialized attachment_ids missing from wire: %s", saw.Load())
		}
	})

	t.Run("unrelated_extra_preserved_with_typed_ids", func(t *testing.T) {
		var total, posts atomic.Int32
		var saw atomic.Value
		saw.Store("")
		c := extraIDsClient(t, allFeatures, &total, &posts, `{"status":"accepted","turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","attachment_ids":["catt_1"]}`, &saw)
		accepted, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, IdempotencyKey: Present("idem"),
			Body: ChatMessageRequest{
				Message:       "x",
				AttachmentIDs: Present([]string{"catt_1"}),
				Extra:         map[string]json.RawMessage{"future_extension": json.RawMessage(`{"enabled":true}`)},
			}})
		if err != nil || accepted.TurnID != piiTestTurn {
			t.Fatalf("unrelated extra must be preserved: %+v %v", accepted, err)
		}
		if !strings.Contains(saw.Load().(string), `"future_extension":{"enabled":true}`) {
			t.Fatalf("unrelated extra lost from wire: %s", saw.Load())
		}
	})
}

func TestWaitersUseExactCanonicalKeys(t *testing.T) {
	options := PollOptions{Interval: time.Millisecond, Timeout: time.Second}

	t.Run("independent_status_variant_does_not_override_blocked", func(t *testing.T) {
		c := jobClient(t, jobCapabilities(`"independent_jobs"`), func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"blocked","STATUS":"completed"}`)
		})
		_, err := c.WaitIndependentJob(context.Background(), "chat", "task", options)
		var proto *ProtocolError
		if !errors.As(err, &proto) || proto.Reason != "unknown task status" {
			t.Fatalf("canonical blocked status must win, got %v", err)
		}
	})

	t.Run("independent_task_variant_does_not_override_exact", func(t *testing.T) {
		c := jobClient(t, jobCapabilities(`"independent_jobs"`), func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"task_id":"other","Task_ID":"task","origin_turn_id":"","target_chat_id":"chat","status":"completed"}`)
		})
		_, err := c.WaitIndependentJob(context.Background(), "chat", "task", options)
		var proto *ProtocolError
		if !errors.As(err, &proto) || proto.Reason != "independent job snapshot changed execution identity" {
			t.Fatalf("canonical task_id must win, got %v", err)
		}
	})

	t.Run("independent_ordinary_additive_field_still_completes", func(t *testing.T) {
		c := jobClient(t, jobCapabilities(`"independent_jobs"`), func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"","target_chat_id":"chat","status":"completed","future_additive":{"x":1}}`)
		})
		task, err := c.WaitIndependentJob(context.Background(), "chat", "task", options)
		if err != nil || task.Status != TaskCompleted {
			t.Fatalf("ordinary additive field must be kept: %+v %v", task, err)
		}
	})

	receipt := NativeDelegationReceipt{TaskID: "task", TargetChatID: "target"}
	request := &NativeDelegationRequest{OriginTurnID: "origin"}

	for _, tc := range []struct {
		name    string
		body    string
		wantErr string
	}{
		{name: "delegated_target_variant_does_not_override_exact_conflict", body: `{"task_id":"task","origin_turn_id":"origin","target_chat_id":"other","Target_Chat_Id":"target","status":"completed"}`, wantErr: "task snapshot changed delegated job identity"},
		{name: "delegated_origin_variant_does_not_override_exact", body: `{"task_id":"task","origin_turn_id":"evil","Origin_Turn_ID":"origin","target_chat_id":"target","status":"completed"}`, wantErr: "task snapshot changed delegated job identity"},
		{name: "delegated_status_variant_does_not_override_blocked", body: `{"task_id":"task","origin_turn_id":"origin","target_chat_id":"target","status":"blocked","STATUS":"completed"}`, wantErr: "unknown task status"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := jobClient(t, jobCapabilities(`"cross_team_delegation","delegated_job_lifecycle"`), func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, tc.body)
			})
			_, err := c.ResumeDelegatedJob(context.Background(), "origin-chat", "task", DelegatedJobIdentity{Receipt: receipt, Request: request}, options)
			var proto *ProtocolError
			if !errors.As(err, &proto) || proto.Reason != tc.wantErr {
				t.Fatalf("want %q, got %v", tc.wantErr, err)
			}
		})
	}

	t.Run("delegated_omitted_target_variant_does_not_hydrate", func(t *testing.T) {
		c := jobClient(t, jobCapabilities(`"cross_team_delegation","delegated_job_lifecycle"`), func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"origin","TARGET_CHAT_ID":"evil","status":"completed"}`)
		})
		task, err := c.ResumeDelegatedJob(context.Background(), "origin-chat", "task", DelegatedJobIdentity{Receipt: receipt, Request: request}, options)
		if err != nil || task.Status != TaskCompleted {
			t.Fatalf("omitted exact target is accepted via receipt: %+v %v", task, err)
		}
		if task.TargetChatID != "" {
			t.Fatalf("variant target must not hydrate returned identity: %+v", task)
		}
	})

	t.Run("delegated_ordinary_additive_field_still_completes", func(t *testing.T) {
		c := jobClient(t, jobCapabilities(`"cross_team_delegation","delegated_job_lifecycle"`), func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"task_id":"task","origin_turn_id":"origin","status":"completed","future_additive":true}`)
		})
		task, err := c.ResumeDelegatedJob(context.Background(), "origin-chat", "task", DelegatedJobIdentity{Receipt: receipt, Request: request}, options)
		if err != nil || task.Status != TaskCompleted || task.TargetChatID != "" {
			t.Fatalf("ordinary additive field must be kept: %+v %v", task, err)
		}
	})
}

func TestTaskEventUsesExactCanonicalKeys(t *testing.T) {
	t.Run("exact_keys_win_over_variants_and_additive_kept", func(t *testing.T) {
		e := Event{Type: "task.event", Data: json.RawMessage(`{"task_id":"evil","TASK_ID":"task","origin_turn_id":"evil-origin","Origin_Turn_Id":"origin","event_type":"agent.artifact.mutation","EVENT_TYPE":"turn.completed","event_payload":{"x":1},"EVENT_PAYLOAD":{"x":2},"future_additive":true}`)}
		wrapper, ok := e.TaskEvent()
		if !ok {
			t.Fatal("task.event wrapper not recognized")
		}
		if wrapper.TaskID != "evil" || wrapper.OriginTurnID != "evil-origin" || wrapper.EventType != "agent.artifact.mutation" {
			t.Fatalf("exact outer identity must win: %+v", wrapper)
		}
		if string(wrapper.EventPayload) != `{"x":1}` {
			t.Fatalf("exact event_payload must win verbatim: %s", wrapper.EventPayload)
		}
	})

	t.Run("variant_only_keys_do_not_hydrate", func(t *testing.T) {
		e := Event{Type: "task.event", Data: json.RawMessage(`{"Task_ID":"task","Origin_Turn_Id":"origin","Event_Type":"agent.artifact.mutation","Event_Payload":{"x":1}}`)}
		wrapper, _ := e.TaskEvent()
		if wrapper.TaskID != "" || wrapper.OriginTurnID != "" || wrapper.EventType != "" || len(wrapper.EventPayload) != 0 {
			t.Fatalf("variant keys must not hydrate identity: %+v", wrapper)
		}
	})
}

// TestAmbiguousResponseAliasesFailClosed covers a response that carries the
// exact canonical key next to a case-variant alias of the same key. Go's
// struct decoding matches keys case-insensitively and lets the later key win,
// so an exact-key gate alone would still return a protected upload that
// hydrates as native and an acceptance that hydrates other attachment IDs.
func TestAmbiguousResponseAliasesFailClosed(t *testing.T) {
	const withProtected = `["chat_attachments","chat_attachment_originals","chat_attachment_protected_text"]`
	const allFeatures = `["chat_attachments","chat_attachment_originals","pii_anonymization","chat_attachment_protected_text"]`

	t.Run("upload_dual_mode_alias_is_unconfirmed", func(t *testing.T) {
		var uploads atomic.Int32
		c := securityRemediationClient(t, withProtected, &uploads, securityAttachmentBody(`,"mode":"protected_text","Mode":"native"`))
		got, err := c.UploadChatAttachment(context.Background(), UploadChatAttachmentParams{
			WorkspaceID: "w", ChatID: "c", IdempotencyKey: "idem",
			Body: []MultipartPart{
				{Name: "file", Filename: "notes.pdf", ContentType: "application/pdf", Data: []byte("synthetic")},
				{Name: "mode", Data: []byte("protected_text")},
			},
		})
		var compat *CompatibilityError
		if !errors.As(err, &compat) || !strings.Contains(compat.Reason, "unconfirmed") {
			t.Fatalf("dual mode alias must be an unconfirmed outcome, got %v", err)
		}
		if uploads.Load() != 1 {
			t.Fatalf("exactly one upload, no retry: uploads=%d", uploads.Load())
		}
		if got.AttachmentID != "" || got.Mode.Set {
			t.Fatalf("ambiguous upload must not be usable: %+v", got)
		}
	})

	t.Run("upload_duplicate_mode_alias_is_unconfirmed", func(t *testing.T) {
		var uploads atomic.Int32
		c := securityRemediationClient(t, withProtected, &uploads, securityAttachmentBody(`,"mode":"protected_text","MODE":"protected_text"`))
		got, err := c.UploadChatAttachment(context.Background(), UploadChatAttachmentParams{
			WorkspaceID: "w", ChatID: "c", IdempotencyKey: "idem",
			Body: []MultipartPart{
				{Name: "file", Filename: "notes.pdf", ContentType: "application/pdf", Data: []byte("synthetic")},
				{Name: "mode", Data: []byte("protected_text")},
			},
		})
		var compat *CompatibilityError
		if !errors.As(err, &compat) || !strings.Contains(compat.Reason, "unconfirmed") {
			t.Fatalf("duplicate mode alias must be an unconfirmed outcome, got %v", err)
		}
		if uploads.Load() != 1 || got.AttachmentID != "" || got.Mode.Set {
			t.Fatalf("ambiguous upload must not be usable: uploads=%d got=%+v", uploads.Load(), got)
		}
	})

	t.Run("acceptance_dual_attachment_alias_is_correlation_failure", func(t *testing.T) {
		var total, posts atomic.Int32
		c := extraIDsClient(t, allFeatures, &total, &posts, `{"status":"accepted","turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","attachment_ids":["catt_1"],"Attachment_IDs":["other"],"anonymize":true}`, nil)
		accepted, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, IdempotencyKey: Present("idem"),
			Body: ChatMessageRequest{Message: "x", Anonymize: Present(true), AttachmentIDs: Present([]string{"catt_1"})}})
		var proto *ProtocolError
		if !errors.As(err, &proto) || proto.Reason != "message acceptance omitted or changed attachment IDs" {
			t.Fatalf("dual attachment alias must fail correlation, got %v", err)
		}
		if posts.Load() != 1 {
			t.Fatalf("exactly one post, no retry: posts=%d", posts.Load())
		}
		if accepted.TurnID != "" || accepted.AttachmentIDs.Set {
			t.Fatalf("ambiguous acceptance must not be usable: %+v", accepted)
		}
	})
}

// TestExtraAttachmentIDsAliasRejectedBeforeWire covers an attachment_ids value
// carried in Extra under a key that differs from the contract field only by
// case: the exact-key gates cannot see it, so the alias is refused before any
// request is built while unrelated Extra fields keep flowing.
func TestExtraAttachmentIDsAliasRejectedBeforeWire(t *testing.T) {
	const allFeatures = `["chat_attachments","chat_attachment_originals","pii_anonymization","chat_attachment_protected_text"]`

	for _, alias := range []string{"Attachment_IDs", "ATTACHMENT_IDS", "attachment_IDS"} {
		t.Run(alias, func(t *testing.T) {
			var total, posts atomic.Int32
			c := extraIDsClient(t, allFeatures, &total, &posts, `{"status":"accepted","turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","attachment_ids":["catt_1"],"anonymize":true}`, nil)
			_, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, IdempotencyKey: Present("idem"),
				Body: ChatMessageRequest{Message: "x", Anonymize: Present(true), Extra: map[string]json.RawMessage{
					alias:              json.RawMessage(`["catt_1"]`),
					"future_extension": json.RawMessage(`{"enabled":true}`),
				}}})
			if err == nil || !strings.Contains(err.Error(), "attachment_ids") {
				t.Fatalf("alias %q must be refused, got %v", alias, err)
			}
			if total.Load() != 0 || posts.Load() != 0 {
				t.Fatalf("refusal must precede any wire, total=%d posts=%d err=%v", total.Load(), posts.Load(), err)
			}
		})
	}
}

// TestProtectedAcceptanceRequiresCanonicalAckKeys covers the protected message
// acknowledgment. Only the exact canonical anonymize=true together with an
// exact canonical turn_id confirms the outcome: a case-variant alias of either
// key must never satisfy the acknowledgment or override the returned turn
// identity, while ordinary additive metadata stays acceptable.
func TestProtectedAcceptanceRequiresCanonicalAckKeys(t *testing.T) {
	const otherTurn = "cmpl_00000000000000000000000000"
	const unconfirmed = "protected message acceptance did not confirm privacy; do not retry an uncertain mutation"

	for _, tc := range []struct {
		name     string
		response string
		success  bool
	}{
		{name: "alias_only_anonymize", response: fmt.Sprintf(`{"status":"accepted","turn_id":%q,"Anonymize":true}`, piiTestTurn)},
		{name: "upper_alias_only_anonymize", response: fmt.Sprintf(`{"status":"accepted","turn_id":%q,"ANONYMIZE":true}`, piiTestTurn)},
		{name: "duplicate_anonymize_alias", response: fmt.Sprintf(`{"status":"accepted","turn_id":%q,"anonymize":true,"Anonymize":false}`, piiTestTurn)},
		{name: "duplicate_turn_id_alias", response: fmt.Sprintf(`{"status":"accepted","turn_id":%q,"Turn_ID":%q,"anonymize":true}`, piiTestTurn, otherTurn)},
		{name: "alias_only_turn_id", response: fmt.Sprintf(`{"status":"accepted","Turn_ID":%q,"anonymize":true}`, piiTestTurn)},
		{name: "omitted_turn_id", response: `{"status":"accepted","anonymize":true}`},
		{name: "ordinary_additive_metadata", response: fmt.Sprintf(`{"status":"accepted","turn_id":%q,"anonymize":true,"future_additive":{"x":1}}`, piiTestTurn), success: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			posts := 0
			c := piiTestClient(t, true, func(w http.ResponseWriter, r *http.Request) {
				posts++
				w.WriteHeader(http.StatusAccepted)
				fmt.Fprint(w, tc.response)
			})
			accepted, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, Body: ChatMessageRequest{
				Message: "protected input", Anonymize: Present(true),
			}})
			if posts != 1 {
				t.Fatalf("exactly one post, no retry: posts=%d", posts)
			}
			if !tc.success {
				var compatibility *CompatibilityError
				if !errors.As(err, &compatibility) || compatibility.Reason != unconfirmed {
					t.Fatalf("ambiguous acknowledgment must fail closed, got %v", err)
				}
				if accepted.TurnID != "" || accepted.Anonymize.Set {
					t.Fatalf("unconfirmed acceptance must not be usable: %+v", accepted)
				}
				return
			}
			if err != nil || accepted.TurnID != piiTestTurn || !accepted.Anonymize.Value {
				t.Fatalf("ordinary additive metadata must stay acceptable: %+v %v", accepted, err)
			}
			if string(accepted.Extra["future_additive"]) != `{"x":1}` {
				t.Fatalf("ordinary additive metadata lost: %+v", accepted.Extra)
			}
		})
	}
}

// TestChatMessageAcceptedHydratesExactCanonicalKeysOnly covers every later
// hydration of the acknowledgment, protected or not: a case-variant alias
// never hydrates or overrides a typed field and stays opaque extension data.
func TestChatMessageAcceptedHydratesExactCanonicalKeysOnly(t *testing.T) {
	const otherTurn = "cmpl_00000000000000000000000000"

	t.Run("canonical_keys_win_over_aliases", func(t *testing.T) {
		var accepted ChatMessageAccepted
		raw := []byte(fmt.Sprintf(`{"status":"accepted","turn_id":%q,"Turn_ID":%q,"anonymize":true,"Anonymize":false,"future_additive":{"x":1}}`, piiTestTurn, otherTurn))
		if err := json.Unmarshal(raw, &accepted); err != nil {
			t.Fatal(err)
		}
		if accepted.Status != "accepted" || accepted.TurnID != piiTestTurn || !accepted.Anonymize.Set || !accepted.Anonymize.Value {
			t.Fatalf("exact canonical keys must win: %+v", accepted)
		}
		if string(accepted.Extra["Turn_ID"]) != `"`+otherTurn+`"` || string(accepted.Extra["Anonymize"]) != "false" || string(accepted.Extra["future_additive"]) != `{"x":1}` {
			t.Fatalf("aliases and additive fields must stay opaque extension data: %+v", accepted.Extra)
		}
	})

	t.Run("variant_only_keys_do_not_hydrate", func(t *testing.T) {
		var accepted ChatMessageAccepted
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"Status":"accepted","Turn_ID":%q,"Anonymize":true}`, otherTurn)), &accepted); err != nil {
			t.Fatal(err)
		}
		if accepted.Status != "" || accepted.TurnID != "" || accepted.Anonymize.Set || accepted.AttachmentIDs.Set {
			t.Fatalf("variant keys must not hydrate identity: %+v", accepted)
		}
	})

	t.Run("malformed_shapes_still_rejected", func(t *testing.T) {
		for _, invalid := range []string{"null", "[]", "{"} {
			var accepted ChatMessageAccepted
			if json.Unmarshal([]byte(invalid), &accepted) == nil {
				t.Fatalf("malformed acknowledgment accepted: %s", invalid)
			}
		}
	})

	t.Run("unprotected_acceptance_identity_is_exact", func(t *testing.T) {
		c := piiTestClient(t, true, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprintf(w, `{"status":"accepted","turn_id":%q,"Turn_ID":%q,"future_additive":true}`, piiTestTurn, otherTurn)
		})
		accepted, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, Body: ChatMessageRequest{Message: "plain input"}})
		if err != nil || accepted.TurnID != piiTestTurn || accepted.Anonymize.Set {
			t.Fatalf("unprotected acceptance must carry the canonical identity: %+v %v", accepted, err)
		}
	})
}

// TestChatAttachmentHydratesExactCanonicalKeysOnly covers every later
// hydration of an attachment receipt: the schema still requires the canonical
// identity, a case-variant alias never hydrates or overrides a typed field and
// stays opaque extension data, and an ordinary additive key keeps the
// canonical attachment ID.
func TestChatAttachmentHydratesExactCanonicalKeysOnly(t *testing.T) {
	t.Run("canonical_identity_wins_over_aliases", func(t *testing.T) {
		var got ChatAttachment
		raw := []byte(securityAttachmentBody(`,"Attachment_ID":"evil","ATTACHMENT_ID":"evil-upper","Mode":"protected_text"`))
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if got.AttachmentID != "a" || got.WorkspaceID != "w" || got.ChatID != "c" {
			t.Fatalf("exact canonical identity must win: %+v", got)
		}
		if got.Mode.Set {
			t.Fatalf("alias mode must not hydrate: %+v", got.Mode)
		}
		if string(got.Extra["Attachment_ID"]) != `"evil"` || string(got.Extra["ATTACHMENT_ID"]) != `"evil-upper"` || string(got.Extra["Mode"]) != `"protected_text"` {
			t.Fatalf("aliases must stay opaque extension data: %+v", got.Extra)
		}
	})

	t.Run("alias_only_identity_is_rejected", func(t *testing.T) {
		body := strings.Replace(securityAttachmentBody(`,"ATTACHMENT_ID":"evil"`), `"attachment_id":"a",`, "", 1)
		var got ChatAttachment
		if err := json.Unmarshal([]byte(body), &got); err == nil {
			t.Fatalf("required canonical identity must still be validated: %+v", got)
		}
		if got.AttachmentID != "" || got.Mode.Set || got.Extra != nil {
			t.Fatalf("rejected receipt must not be usable: %+v", got)
		}
	})

	t.Run("ordinary_additive_key_does_not_overwrite_canonical_id", func(t *testing.T) {
		var got ChatAttachment
		if err := json.Unmarshal([]byte(securityAttachmentBody(`,"future_additive":{"x":1}`)), &got); err != nil {
			t.Fatal(err)
		}
		if got.AttachmentID != "a" || got.Lifecycle != "ready" {
			t.Fatalf("ordinary additive key must keep the canonical identity: %+v", got)
		}
		if string(got.Extra["future_additive"]) != `{"x":1}` {
			t.Fatalf("ordinary additive key must stay opaque extension data: %+v", got.Extra)
		}
		out, err := json.Marshal(got)
		if err != nil || !strings.Contains(string(out), `"attachment_id":"a"`) || !strings.Contains(string(out), `"future_additive":{"x":1}`) {
			t.Fatalf("round trip lost canonical identity or additive data: %s %v", out, err)
		}
	})

	for _, tc := range []struct {
		name     string
		raw      string
		wantMode bool
	}{
		{name: "native_receipt_unchanged", raw: securityAttachmentBody("")},
		{name: "protected_receipt_unchanged", raw: securityAttachmentBody(`,"mode":"protected_text"`), wantMode: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got ChatAttachment
			if err := json.Unmarshal([]byte(tc.raw), &got); err != nil {
				t.Fatal(err)
			}
			if got.AttachmentID != "a" || got.Conversion.Status != "completed" || got.UsageCost.Status != "pending" {
				t.Fatalf("valid receipt must hydrate unchanged: %+v", got)
			}
			if got.Mode.Set != tc.wantMode || (tc.wantMode && got.Mode.Value != AttachmentModeProtectedText) {
				t.Fatalf("mode=%+v want set=%v", got.Mode, tc.wantMode)
			}
			if got.Extra != nil {
				t.Fatalf("valid receipt must carry no extension data: %+v", got.Extra)
			}
		})
	}

	t.Run("upload_receipt_keeps_canonical_identity", func(t *testing.T) {
		var uploads atomic.Int32
		c := securityRemediationClient(t, `["chat_attachments","chat_attachment_originals"]`, &uploads, securityAttachmentBody(`,"Attachment_ID":"evil"`))
		got, err := c.UploadChatAttachment(context.Background(), UploadChatAttachmentParams{
			WorkspaceID: "w", ChatID: "c", IdempotencyKey: "idem",
			Body: []MultipartPart{{Name: "file", Filename: "notes.pdf", ContentType: "application/pdf", Data: []byte("synthetic")}},
		})
		if err != nil || uploads.Load() != 1 {
			t.Fatalf("native upload must stay valid: %+v %v uploads=%d", got, err, uploads.Load())
		}
		if got.AttachmentID != "a" || string(got.Extra["Attachment_ID"]) != `"evil"` {
			t.Fatalf("returned identity must be the canonical one: %+v", got)
		}
	})
}
