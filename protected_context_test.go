package envai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func newPIIProtocolClient(t *testing.T, advertised bool, handler http.HandlerFunc) *Client {
	t.Helper()
	return testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			cap := testCapabilities
			if advertised {
				cap = strings.ReplaceAll(cap, `"features":[]`, `"features":["pii_anonymization","protected_client_context_v1","tool_pii_policy_v1"]`)
			}
			fmt.Fprint(w, cap)
			return
		}
		handler(w, r)
	})
}

func TestProtectedContextRoundtripAndCallScopedPII(t *testing.T) {
	const answer = `{"turn_id":"cmpl_01j5abcdefghjkmnpqrstvwxyz","messages":[{"role":"user","content":"[CITY_1]"},{"role":"assistant","content":"","tool_calls":[{"id":"call_1","name":"fixture","arguments":"{}"}]},{"role":"tool","content":"{\"value\":1}","tool_call_id":"call_1"}],"source_seq":42,"dictionary_revision":7,"receipt":"opaque-synthetic-receipt","dictionary":{"[CITY_1]":"Synthetic"}}`
	var gotSnapshot, gotSend, gotOutput bool
	c := newPIIProtocolClient(t, true, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/protected-context"):
			gotSnapshot = true
			if r.Method != "GET" || r.URL.Query().Get("turn_id") != piiTestTurn || r.Header.Get("Cache-Control") != "no-store" {
				t.Error("bad recovery wire")
			}
			fmt.Fprint(w, answer)
		case strings.HasSuffix(r.URL.Path, "/messages"):
			gotSend = true
			var req map[string]json.RawMessage
			if json.NewDecoder(r.Body).Decode(&req) != nil {
				t.Error("bad body")
			}
			if string(req["anonymize"]) != "true" || req["dictionary"] != nil || r.Header.Get("Idempotency-Key") != "synthetic-idem" {
				t.Error("bad protected request")
			}
			var before, after any
			json.Unmarshal([]byte(answer), &before)
			json.Unmarshal(req["protected_context"], &after)
			b, _ := json.Marshal(before)
			a, _ := json.Marshal(after)
			if string(b) != string(a) {
				t.Error("snapshot altered")
			}
			if !strings.Contains(string(req["tool_pii_fields"]), `"/query"`) {
				t.Error("missing selection")
			}
			w.WriteHeader(202)
			fmt.Fprintf(w, `{"status":"accepted","turn_id":%q,"anonymize":true}`, piiTestTurn)
		case strings.HasSuffix(r.URL.Path, "/tool-output"):
			gotOutput = true
			var req ToolOutputRequest
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.CallID != "tc_fixture" || !req.PIIFields.Set || len(req.PIIFields.Value) != 1 || req.PIIFields.Value[0] != "/response" {
				t.Error("missing exact call selection")
			}
			w.WriteHeader(204)
		default:
			t.Error("unexpected route")
			w.WriteHeader(500)
		}
	})
	snap, err := c.RecoverProtectedContext(context.Background(), RecoverProtectedContextParams{ChatID: piiTestChat, TurnID: piiTestTurn})
	if err != nil || snap.DictionaryRevision != 7 {
		t.Fatalf("context recovery failed: %v", err)
	}
	_, err = c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, IdempotencyKey: Present("synthetic-idem"), Body: ChatMessageRequest{Message: "new", Anonymize: Present(true), ProtectedContext: Present(snap.Input()), ResumeAfterSeq: Present(int64(47)), ToolPIIFields: Present(map[string]ToolPIISelection{"fixture": {Input: Present([]string{"/query"})}})}})
	if err != nil {
		t.Fatal(err)
	}
	err = c.ResolveChatTool(context.Background(), ResolveChatToolParams{ChatID: piiTestChat, Body: ToolOutputRequest{CallID: "tc_fixture", Output: "{}", PIIFields: Present([]string{"/response"})}})
	if err != nil || !gotSnapshot || !gotSend || !gotOutput {
		t.Fatalf("incomplete wire flow: %v", err)
	}
}

func TestProtectedContextRejectsWrongTurnAndUnconfirmedAdmission(t *testing.T) {
	bad := newPIIProtocolClient(t, true, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"turn_id":"cmpl_00000000000000000000000000","messages":[{"role":"user","content":"synthetic"}],"source_seq":1,"dictionary_revision":1,"receipt":"opaque","dictionary":{}}`)
	})
	snap, err := bad.RecoverProtectedContext(context.Background(), RecoverProtectedContextParams{ChatID: piiTestChat, TurnID: piiTestTurn})
	if err == nil || snap.Receipt != "" {
		t.Fatal("mismatched context escaped")
	}
	no := newPIIProtocolClient(t, false, func(http.ResponseWriter, *http.Request) { t.Error("unsupported endpoint reached") })
	if _, err = no.RecoverProtectedContext(context.Background(), RecoverProtectedContextParams{ChatID: piiTestChat, TurnID: piiTestTurn}); err == nil {
		t.Fatal("missing feature accepted")
	}
	ctx := ProtectedContextInput{TurnID: piiTestTurn, Messages: []ProtectedContextMessage{{Role: "user", Content: "synthetic"}}, SourceSeq: 1, DictionaryRevision: 1, Receipt: "opaque", Dictionary: PIIDictionary{}}
	for _, a := range []bool{false, true} {
		if _, err = no.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, Body: ChatMessageRequest{Message: "new", Anonymize: Present(a), ProtectedContext: Present(ctx)}}); err == nil {
			t.Fatal("invalid context admitted")
		}
	}
}

func TestToolRegistryPIIPolicyAndIndependentOutputs(t *testing.T) {
	mapping := ToolPIIFieldMap{"/id": PIIFieldNone, "/response": PIIFieldOptional}
	reg, err := NewRegistry(Tool{Name: "fixture", Parameters: json.RawMessage(`{"type":"object"}`), PII: Present(ToolPIIPolicy{Output: Present(mapping)}), Handler: func(context.Context, ToolInvocation) (ToolResult, error) { return JSONResult(nil) }})
	if err != nil {
		t.Fatal(err)
	}
	mapping["/response"] = PIIFieldRequired
	definitions := reg.Definitions()
	if definitions[0].PII.Value.Output.Value["/response"] != PIIFieldOptional {
		t.Fatal("policy was not pinned")
	}
	definitions[0].PII.Value.Output.Value["/response"] = PIIFieldRequired
	if reg.Definitions()[0].PII.Value.Output.Value["/response"] != PIIFieldOptional {
		t.Fatal("mutable definitions leak")
	}
	with := ToolOutputRequest{CallID: "tc_1", Output: "{}", PIIFields: Present([]string{"/response"})}
	without := ToolOutputRequest{CallID: "tc_2", Output: "{}"}
	b, _ := json.Marshal(with)
	a, _ := json.Marshal(without)
	if !strings.Contains(string(b), "pii_fields") || strings.Contains(string(a), "pii_fields") {
		t.Fatal("optional call selection persisted")
	}
}

func TestProtectedContextRecoveryErrorCodesRemainSafe(t *testing.T) {
	for _, tc := range []struct {
		name       string
		get        bool
		status     int
		code, want string
	}{
		{"get_conflict", true, 409, "protected_context_unavailable", "protected_context_unavailable"},
		{"get_unavailable", true, 503, "protected_context_unavailable", "protected_context_unavailable"},
		{"post_invalid", false, 422, "invalid_protected_context", "invalid_protected_context"},
		{"post_conflict", false, 409, "protected_context_conflict", "protected_context_conflict"},
		{"unknown_get", true, 409, "synthetic_private_value", ""},
		{"unknown_post", false, 409, "synthetic_private_value", ""},
		{"wrong_status", false, 422, "protected_context_conflict", ""},
		{"wrong_endpoint", true, 409, "protected_context_conflict", ""},
		{"wrong_get_status", true, 422, "protected_context_unavailable", ""},
		{"wrong_post_endpoint", false, 409, "protected_context_unavailable", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newPIIProtocolClient(t, true, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Request-ID", "synthetic_private_value")
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"error":{"code":%q,"type":"synthetic_private_value","message":"synthetic_private_value","details":{"secret":"synthetic_private_value"}}}`, tc.code)
			})
			var err error
			if tc.get {
				_, err = c.RecoverProtectedContext(context.Background(), RecoverProtectedContextParams{ChatID: piiTestChat, TurnID: piiTestTurn})
			} else {
				ctx := ProtectedContextInput{TurnID: piiTestTurn, Messages: []ProtectedContextMessage{{Role: "user", Content: "synthetic"}}, SourceSeq: 1, DictionaryRevision: 1, Receipt: "opaque", Dictionary: PIIDictionary{}}
				_, err = c.SendChatMessage(context.Background(), SendChatMessageParams{ChatID: piiTestChat, IdempotencyKey: Present("synthetic"), Body: ChatMessageRequest{Message: "new", Anonymize: Present(true), ProtectedContext: Present(ctx)}})
			}
			var api *APIError
			if !errors.As(err, &api) || api.Status != tc.status || api.Code != tc.want || api.Type != "" || api.Message != "" || api.RequestID != "" || len(api.Details) != 0 || strings.Contains(fmt.Sprintf("%+v %#v", err, api), "synthetic_private_value") {
				t.Fatal("unexpected or unsanitized protected error")
			}
		})
	}
}
