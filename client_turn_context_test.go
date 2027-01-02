package envai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestClientOwnedTurnExactWireAndGuards(t *testing.T) {
	for _, tc := range []struct {
		name       string
		capability bool
		key        bool
		digest     string
		wantPost   bool
		wantErr    bool
	}{
		{"accepted", true, true, "dabab971fd9150ea8d803e8a761f7d4d63193812cefd8d83ac39b9a25f28c607", true, false},
		{"missing capability", false, true, "", false, true},
		{"missing idempotency", true, false, "", false, true},
		{"missing digest", true, true, "", true, true},
		{"mismatched digest", true, true, strings.Repeat("a", 64), true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			posts := 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/capabilities") {
					caps := testCapabilities
					if tc.capability {
						caps = strings.Replace(caps, `"features":[]`, `"features":["client_turn_context_v1"]`, 1)
					}
					io.WriteString(w, caps)
					return
				}
				posts++
				if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, "/chats/qa/messages-with-model") || r.Header.Get("Authorization") != "Bearer fixture-key" || r.Header.Get("Idempotency-Key") != "qa-key" || r.Header.Get(ContractHeader) != "3" {
					t.Errorf("wrong route or headers: %s %s", r.Method, r.URL.Path)
				}
				raw, _ := io.ReadAll(r.Body)
				var got map[string]any
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				want := `{"message":"test","model":"vendor/model","client_turn_context":{"system_prompt":"prompt","tools":[{"name":"read","description":"read fixture","parameters":{"type":"object","properties":{}},"timeout_seconds":600}]}}`
				var expected map[string]any
				_ = json.Unmarshal([]byte(want), &expected)
				a, _ := json.Marshal(got)
				b, _ := json.Marshal(expected)
				if string(a) != string(b) {
					t.Errorf("wrong request: %s", a)
				}
				w.WriteHeader(202)
				receipt := map[string]any{"status": "accepted", "turn_id": "cmpl_01j5abcdefghjkmnpqrstvwxyz"}
				if tc.digest != "" {
					receipt["client_turn_context_digest"] = tc.digest
				}
				_ = json.NewEncoder(w).Encode(receipt)
			})
			req := SendChatMessageWithModelParams{ChatID: "qa", Body: ChatMessageWithModelRequest{Message: "test", Model: "vendor/model", ClientTurnContext: ClientTurnContext{SystemPrompt: "prompt", Tools: []ClientTurnTool{{Name: "read", Description: "read fixture", Parameters: map[string]json.RawMessage{"type": json.RawMessage(`"object"`), "properties": json.RawMessage(`{}`)}, TimeoutSeconds: Present(int64(600))}}}}}
			if tc.key {
				req.IdempotencyKey = Present("qa-key")
			}
			out, err := c.SendChatMessageWithModel(context.Background(), req)
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected result %v", err)
			}
			if (posts == 1) != tc.wantPost {
				t.Fatalf("wrong number of posts: %d", posts)
			}
			if !tc.wantErr && (!out.ClientTurnContextDigest.Set || out.ClientTurnContextDigest.Value != tc.digest) {
				t.Fatal("wrong digest")
			}
		})
	}
}
