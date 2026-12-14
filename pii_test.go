package envai

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	piiTestChat = "cht_01j5abcdefghjkmnpqrstvwxyz"
	piiTestTurn = "cmpl_01j5abcdefghjkmnpqrstvwxyz"
)

func piiTestClient(t *testing.T, advertised bool, handler http.HandlerFunc) *Client {
	t.Helper()
	return testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			caps := testCapabilities
			if advertised {
				caps = strings.ReplaceAll(caps, `"features":[]`, `"features":["pii_anonymization"]`)
			}
			fmt.Fprint(w, caps)
			return
		}
		handler(w, r)
	})
}

func TestProtectedMessageRequiresPositiveAcknowledgment(t *testing.T) {
	for _, tc := range []struct {
		name       string
		advertised bool
		status     int
		suffix     string
		success    bool
	}{
		{name: "missing capability", advertised: false},
		{name: "omitted protection", advertised: true, status: 202},
		{name: "denied protection", advertised: true, status: 202, suffix: `,"anonymize":false`},
		{name: "wrong http status", advertised: true, status: 200, suffix: `,"anonymize":true`},
		{name: "explicit protection", advertised: true, status: 202, suffix: `,"anonymize":true`, success: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			posts := 0
			c := piiTestClient(t, tc.advertised, func(w http.ResponseWriter, r *http.Request) {
				posts++
				var req ChatMessageRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.Anonymize.Value ||
					req.Dictionary.Value["[CITY_1]"] != "Synthetic" {
					t.Error("privacy options not wired")
				}
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"status":"accepted","turn_id":%q%s}`, piiTestTurn, tc.suffix)
			})
			accepted, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, Body: ChatMessageRequest{
				Message: "protected input", Anonymize: Present(true), Dictionary: Present(PIIDictionary{"[CITY_1]": "Synthetic"}),
			}})
			if tc.success && (err != nil || !accepted.Anonymize.Value) {
				t.Fatalf("protected receipt not decoded: %v", err)
			}
			if !tc.success {
				var compatibility *CompatibilityError
				if !errors.As(err, &compatibility) || accepted.TurnID != "" {
					t.Fatalf("should fail closed: %v", err)
				}
			}
			if (tc.advertised && posts != 1) || (!tc.advertised && posts != 0) {
				t.Fatalf("unexpected post count: %d", posts)
			}
		})
	}
}

func TestInvalidPrivacyInputFailsBeforeHTTP(t *testing.T) {
	for _, tc := range []ChatMessageRequest{
		{Message: "test", Anonymize: Null[bool]()},
		{Message: "test", Dictionary: Present(PIIDictionary{"[CITY_1]": "Synthetic"})},
		{Message: "test", Anonymize: Present(true), Dictionary: Present(PIIDictionary{"bad": "Synthetic"})},
		{Message: "test", AttachmentIDs: Null[[]string]()},
		{Message: "test", Extra: map[string]json.RawMessage{"anonymize": json.RawMessage(`"true"`)}},
	} {
		c := testClient(t, func(http.ResponseWriter, *http.Request) { t.Error("invalid privacy input made a request") })
		if _, err := c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, Body: tc}); err == nil {
			t.Error("expected invalid privacy input to fail")
		}
	}
}

// A protected turn that carries attachments is only safe with an explicitly
// advertised protected attachment resolver. Without one the turn is refused
// locally and is never downgraded to a plain request.
func TestProtectedAttachmentTurnRequiresAdvertisedResolver(t *testing.T) {
	for _, tc := range []struct {
		name     string
		features string
		wantPost bool
		reason   string
	}{
		{name: "protected_text", features: `["chat_attachments","chat_attachment_originals","pii_anonymization","chat_attachment_protected_text"]`, wantPost: true},
		{name: "ocr", features: `["chat_attachments","chat_attachment_originals","pii_anonymization","chat_attachment_ocr_pii"]`, wantPost: true},
		{name: "direct_text", features: `["chat_attachments","chat_attachment_originals","pii_anonymization","chat_attachment_direct_text_pii"]`, wantPost: true},
		{name: "no_resolver", features: `["chat_attachments","chat_attachment_originals","pii_anonymization"]`, reason: "server does not advertise a protected attachment resolver"},
		{name: "no_pii", features: `["chat_attachments","chat_attachment_originals","chat_attachment_ocr_pii"]`, reason: "server does not advertise pii_anonymization"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			posts := 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/capabilities") {
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(w, `{"protocol_version":3,"contract_version":3,"supported_contract_versions":[2,3],"legacy_v2_mode":"historical_reads_replay_only","families":[],"event_types":[],"tool_kinds":[],"features":%s}`, tc.features)
					return
				}
				posts++
				var request ChatMessageRequest
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil || !request.Anonymize.Value || len(request.AttachmentIDs.Value) != 1 {
					t.Error("protected attachment turn not wired")
				}
				w.WriteHeader(202)
				fmt.Fprintf(w, `{"status":"accepted","turn_id":%q,"attachment_ids":["catt_fixture"],"anonymize":true}`, piiTestTurn)
			})
			accepted, err := c.SendChatMessage(context.Background(), SendChatMessageParams{
				ChatID:         piiTestChat,
				IdempotencyKey: Present("idem-protected-attachment"),
				Body: ChatMessageRequest{
					Message:       "read this",
					Anonymize:     Present(true),
					AttachmentIDs: Present([]string{"catt_fixture"}),
				},
			})
			if tc.wantPost {
				if err != nil || posts != 1 || !accepted.Anonymize.Value || accepted.TurnID != piiTestTurn {
					t.Fatalf("protected attachment turn not accepted: %v posts=%d accepted=%+v", err, posts, accepted)
				}
				return
			}
			var compatibility *CompatibilityError
			if !errors.As(err, &compatibility) || compatibility.Reason != tc.reason || posts != 0 {
				t.Fatalf("want %q without any message request, got %v posts=%d", tc.reason, err, posts)
			}
		})
	}
}

func TestDictionaryRecoveryScopeAndSanitizedFailure(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"chat", "turn", "wrong_chat", "wrong_turn", "wrong_shape", "missing", "wrong_version"} {
		t.Run(name, func(t *testing.T) {
			turn := name == "turn" || name == "wrong_turn" || name == "wrong_shape"
			c := piiTestClient(t, true, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Cache-Control") != "no-store" {
					t.Error("missing no-store request")
				}
				if got := r.URL.Query().Get("turn_id"); (turn && got != piiTestTurn) || (!turn && got != "") {
					t.Error("dictionary query not scoped as requested")
				}
				if name == "missing" || name == "wrong_version" {
					if name == "wrong_version" {
						w.Header().Set(ContractHeader, "2")
					}
					w.WriteHeader(404)
					fmt.Fprint(w, `{"error":{"type":"secret_detail","code":"secret_fixture","message":"secret_fixture","details":{"secret_fixture":true}}}`)
					return
				}
				chatID := piiTestChat
				if name == "wrong_chat" {
					chatID = "cht_00000000000000000000000000"
				}
				if turn && name != "wrong_shape" {
					turnID := piiTestTurn
					if name == "wrong_turn" {
						turnID = "cmpl_00000000000000000000000000"
					}
					fmt.Fprintf(w, `{"chat_id":%q,"turn_id":%q,"dictionary_revision":2,"dictionary_delta":{"[CITY_1]":"Synthetic"}}`, chatID, turnID)
				} else {
					fmt.Fprintf(w, `{"chat_id":%q,"dictionary_revision":2,"dictionary":{"[CITY_1]":"Synthetic"}}`, chatID)
				}
			})
			req := RecoverChatDictionaryParams{ChatID: piiTestChat}
			if turn {
				req.TurnID = Present(piiTestTurn)
			}
			got, err := c.RecoverChatDictionary(ctx, req)
			switch name {
			case "chat":
				if err != nil || got.Chat == nil || got.Turn != nil || got.Chat.Dictionary["[CITY_1]"] != "Synthetic" {
					t.Fatalf("chat recovery failed: %v", err)
				}
			case "turn":
				if err != nil || got.Chat != nil || got.Turn == nil || got.Turn.DictionaryRevision != 2 || got.Turn.DictionaryDelta["[CITY_1]"] != "Synthetic" {
					t.Fatalf("turn recovery failed: %v", err)
				}
			case "wrong_version":
				var compatibility *CompatibilityError
				if !errors.As(err, &compatibility) || compatibility.Cause != nil {
					t.Fatal("expected sanitized incompatibility for a wrong-version response")
				}
			case "missing":
				var api *APIError
				if !errors.As(err, &api) || api.Status != 404 || api.Type != "" || api.Code != "" || api.Message != "" || len(api.Details) != 0 {
					t.Fatal("expected sanitized not-found response classified from the status alone")
				}
			default:
				if err == nil || got.Chat != nil || got.Turn != nil {
					t.Fatal("out-of-scope dictionary data returned")
				}
			}
		})
	}
}

func TestPrivacyEventPayloadAndTurnLinkage(t *testing.T) {
	const envelope = `{"v":3,"id":"evt_00000000000000000000000000","seq":2,"ts":"2026-12-01T10:00:00Z","chat_id":%q,"turn_id":%q,"agent":null,"type":%q,"data":%s}`
	payload := fmt.Sprintf(`{"turn_id":%q,"dictionary_delta":{"[CITY_1]":"Synthetic"},"dictionary_revision":2}`, piiTestTurn)
	raw := []byte(fmt.Sprintf(envelope, piiTestChat, piiTestTurn, "turn.dictionary.delta", payload))
	event, err := DecodeEvent(raw)
	if err != nil {
		t.Fatal(err)
	}
	out, err := event.TypedPayload()
	delta, ok := out.(ATPTurnDictionaryDelta)
	if !ok || err != nil || delta.DictionaryRevision != 2 || delta.TurnID != piiTestTurn || delta.DictionaryDelta["[CITY_1]"] != "Synthetic" {
		t.Fatal("expected typed privacy event")
	}
	if _, err = DecodeEvent([]byte(fmt.Sprintf(envelope, piiTestChat, "cmpl_00000000000000000000000000", "turn.dictionary.delta", payload))); err == nil {
		t.Fatal("privacy event with mismatched turn was accepted")
	}
}

func TestScopedToolVerifierChecksPositiveProofAndRequiresLocalContext(t *testing.T) {
	_, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	kid := "fixture-verifier-key"
	calls := 0
	c := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		pub := private.Public().(ed25519.PublicKey)
		fmt.Fprintf(w, `{"keys":[{"kty":"OKP","crv":"Ed25519","use":"sig","kid":%q,"x":%q}]}`, kid, base64.RawURLEncoding.EncodeToString(pub))
	})
	request := ToolRequest{
		CallID: "tc_01j5abcdefghjkmnpqrstvwxyz", ToolName: "fixture_echo", Kind: "client",
		Args: json.RawMessage(`{}`), Signature: Signature{Alg: "EdDSA", Kid: kid},
	}
	legacyMessage := request.CallID + "\n" + request.ToolName + "\n{}"
	request.Signature.Sig = base64.RawURLEncoding.EncodeToString(ed25519.Sign(private, []byte(legacyMessage)))
	message := "envai-teams:client-tool:scope:v1\n" + piiTestChat + "\n" + piiTestTurn + "\n" + legacyMessage
	request.Signature.Scoped = &ScopedToolSignature{
		Version: 1, Kid: kid, Sig: base64.RawURLEncoding.EncodeToString(ed25519.Sign(private, []byte(message))),
	}
	event := fixture[struct{ Request Event }](t, "parity/fixtures.json").Request
	turn := piiTestTurn
	event.V, event.ChatID, event.TurnID = 3, piiTestChat, &turn
	// Retain the other required tool metadata from the canonical fixture.
	var payload map[string]any
	if err := json.Unmarshal(event.Data, &payload); err != nil {
		t.Fatal(err)
	}
	payload["call_id"], payload["tool_name"], payload["args"], payload["signature"] = request.CallID, request.ToolName, request.Args, request.Signature
	event.Data, err = json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &Verifier{Client: c}
	ctx := context.Background()
	if err := verifier.VerifyScoped(ctx, event, piiTestChat, "cmpl_00000000000000000000000000"); err == nil || calls != 0 {
		t.Fatal("foreign expected turn must be rejected before key lookup")
	}
	if err := verifier.VerifyScoped(ctx, event, piiTestChat, piiTestTurn); err != nil || calls != 1 {
		t.Fatalf("valid foreground proof: err=%v lookups=%d", err, calls)
	}
	request.Signature.Scoped = nil
	payload["signature"] = request.Signature
	event.Data, _ = json.Marshal(payload)
	if err := verifier.VerifyScoped(ctx, event, piiTestChat, piiTestTurn); err == nil {
		t.Fatal("scoped verification must not fall back to the legacy proof")
	}
	if err := verifier.Verify(ctx, request); err != nil {
		t.Fatal("legacy verification no longer works", err)
	}
}

func TestRunTurnUsesProtectedReceiptAndTypedTerminal(t *testing.T) {
	posted := make(chan struct{})
	c := piiTestClient(t, true, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/events"):
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: {\"v\":3,\"id\":\"evt_00000000000000000000000000\",\"seq\":0,\"ts\":\"2026-12-01T10:00:00Z\",\"chat_id\":%q,\"turn_id\":null,\"agent\":null,\"type\":\"ping\",\"data\":{}}\n\n", piiTestChat)
			w.(http.Flusher).Flush()
			select {
			case <-posted:
			case <-r.Context().Done():
				return
			}
			const envelope = `{"v":3,"id":%q,"seq":%d,"ts":"2026-12-01T10:00:00Z","chat_id":%q,"turn_id":%q,"agent":null,"type":%q,"data":%s}`
			type eventFixture struct{ kind, data string }
			const usage = `{"input_tokens":0,"output_tokens":0,"cost_usd":null,"duration_ms":0}`
			for i, event := range []eventFixture{
				{"turn.anonymization.started", fmt.Sprintf(`{"turn_id":%q}`, piiTestTurn)},
				{"turn.anonymization.finished", fmt.Sprintf(`{"turn_id":%q,"status":"succeeded"}`, piiTestTurn)},
				{"turn.completed", fmt.Sprintf(`{"turn_id":%q,"finish_reason":"stop","usage":%s,"cost":null,"chat_usage":%s,"chat_cost":null,"anonymize":true,"dictionary_revision":1,"dictionary_delta":{"[CITY_1]":"Synthetic"}}`, piiTestTurn, usage, usage)},
			} {
				fmt.Fprint(w, "data: ")
				fmt.Fprintf(w, envelope, fmt.Sprintf("evt_%026d", i+1), i+1, piiTestChat, piiTestTurn, event.kind, event.data)
				fmt.Fprint(w, "\n\n")
			}
		case strings.HasSuffix(r.URL.Path, "/messages"):
			var req ChatMessageRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.Anonymize.Value || req.Dictionary.Value["[CITY_1]"] != "Synthetic" {
				t.Error("RunTurn did not forward privacy input")
			}
			w.WriteHeader(202)
			fmt.Fprintf(w, `{"status":"accepted","turn_id":%q,"anonymize":true}`, piiTestTurn)
			close(posted)
		default:
			t.Error("unexpected request")
			w.WriteHeader(500)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var observed []string
	result, err := c.RunTurn(ctx, piiTestChat, "fixture", TurnOptions{
		Anonymize: true, Dictionary: PIIDictionary{"[CITY_1]": "Synthetic"},
		OnEvent: func(e Event) error { observed = append(observed, e.Type); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(observed, ",") != "turn.anonymization.started,turn.anonymization.finished,turn.completed" {
		t.Fatal("expected scoped events in stream order", observed)
	}
	payload, err := result.Terminal.TypedPayload()
	terminal, ok := payload.(ATPTurnCompleted)
	if err != nil || !ok || !terminal.Anonymize.Value || terminal.DictionaryDelta.Value["[CITY_1]"] != "Synthetic" {
		t.Fatal("expected typed protected completion")
	}
}
