package envai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// These regression cases pin the shared parity corpus semantics that the Go
// client must satisfy. They are written against the current public surface so
// they compile before the behavior changes and fail until they land.

func parityCapabilities(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set(ContractHeader, "3")
	fmt.Fprint(w, `{"protocol_version":3,"contract_version":3,"supported_contract_versions":[2,3],"legacy_v2_mode":"historical_reads_replay_only","families":[],"event_types":[],"tool_kinds":[],"features":["chat_attachments","chat_attachment_originals","pii_anonymization","detached_background","independent_jobs","delegated_job_lifecycle","cross_team_delegation"]}`)
}

// A server error envelope on a negotiated route is the server answer and must
// surface as an API error. Only a genuine upgrade signal or an envelope-less
// answer may stay a compatibility failure.
func TestParityServerErrorEnvelopesSurfaceAPIError(t *testing.T) {
	for _, tc := range []struct {
		name          string
		status        int
		body          string
		wantAPI       bool
		wantType      string
		wantCode      string
		wantCompatErr bool
	}{
		{name: "attachment_disabled_426", status: 426, body: `{"error":{"code":"chat_attachments_unavailable","type":"chat_attachments_unavailable","message":"chat attachments unavailable"}}`, wantAPI: true, wantType: "chat_attachments_unavailable", wantCode: "chat_attachments_unavailable"},
		{name: "upgrade_required_426", status: 426, body: `{"error":{"code":"contract_upgrade_required","type":"compatibility_error","message":"upgrade"}}`, wantCompatErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/capabilities") {
					parityCapabilities(t, w)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			})
			c.config.NativeTasks = true
			_, err := c.UploadChatAttachment(context.Background(), UploadChatAttachmentParams{
				WorkspaceID:    "wsp_01j5abcdefghjkmnpqrstvwxyz",
				ChatID:         "cht_01j5abcdefghjkmnpqrstvwxyz",
				IdempotencyKey: "idem",
				Body:           []MultipartPart{{Name: "file", Filename: "notes.pdf", ContentType: "application/pdf", Data: []byte("synthetic")}},
			})
			var api *APIError
			var compatibility *CompatibilityError
			if tc.wantAPI {
				if !errors.As(err, &api) || errors.As(err, &compatibility) || api.Status != tc.status || api.Type != tc.wantType || (tc.wantCode != "" && api.Code != tc.wantCode) {
					t.Fatalf("want API error %d/%s, got %v", tc.status, tc.wantType, err)
				}
				return
			}
			if !errors.As(err, &compatibility) {
				t.Fatalf("want compatibility error, got %v", err)
			}
		})
	}
}

func TestParityChatStreamNotFoundSurfacesAPIError(t *testing.T) {
	for _, tc := range []struct {
		name          string
		body          string
		wantAPI       bool
		wantType      string
		wantCompatErr bool
	}{
		{name: "chat_not_found", body: `{"error":{"type":"not_found","message":"chat not found"}}`, wantAPI: true, wantType: "not_found"},
		{name: "task_unknown", body: `{"error":{"type":"not_found","code":"task_unknown","message":"unknown"}}`, wantAPI: true, wantType: "not_found"},
		{name: "bare_404", body: ``, wantCompatErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(404)
				fmt.Fprint(w, tc.body)
			})
			c.config.NativeTasks = true
			stream, err := c.StreamChatEvents(context.Background(), StreamChatEventsParams{ChatID: "cht_01j5abcdefghjkmnpqrstvwxyz", After: Present(int64(0))})
			if stream != nil {
				stream.Close()
			}
			var api *APIError
			var compatibility *CompatibilityError
			if tc.wantAPI {
				if !errors.As(err, &api) || errors.As(err, &compatibility) || api.Status != 404 || api.Type != tc.wantType {
					t.Fatalf("want API 404 %s, got %v", tc.wantType, err)
				}
				return
			}
			if !errors.As(err, &compatibility) {
				t.Fatalf("want compatibility error, got %v", err)
			}
		})
	}
}

// A private dictionary 404 is classified from the HTTP status alone. A failed
// privacy read is not a safe channel for server text: the returned type, code,
// message and details never reach the caller.
func TestParityDictionaryNotFoundIsClassifiedFromStatusOnly(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			parityCapabilities(t, w)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(404)
		fmt.Fprint(w, `{"error":{"type":"not_found","code":"secret_code","message":"dictionary not found","details":{"secret":true}}}`)
	})
	_, err := c.RecoverChatDictionary(context.Background(), RecoverChatDictionaryParams{ChatID: "cht_01j5abcdefghjkmnpqrstvwxyz"})
	var api *APIError
	if !errors.As(err, &api) || api.Status != 404 || api.Type != "" || api.Code != "" || api.Message != "" || len(api.Details) != 0 {
		t.Fatalf("want sanitized API 404 classified from the status alone, got %#v (%v)", api, err)
	}
}

// A dictionary without anonymize is refused locally: no dictionary value ever
// reaches the wire and not even a capability preflight is sent.
func TestParityDictionaryWithoutAnonymizeIsRefusedLocally(t *testing.T) {
	requests := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			parityCapabilities(t, w)
			return
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
	})
	_, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: "cht_01j5abcdefghjkmnpqrstvwxyz", Body: ChatMessageRequest{
		Message:    "hello",
		Dictionary: Present(PIIDictionary{"[FULLNAME_1]": "Mario Rossi"}),
	}})
	var local *LocalUnsupportedError
	if !errors.As(err, &local) || local.Reason != "a dictionary requires anonymize=true" || requests != 0 {
		t.Fatalf("want a local refusal with zero wire, got %v (requests=%d)", err, requests)
	}
}
