package envai

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func matchScopedWirePath(op OperationMetadata, actual string) bool {
	expected := op.Path
	if strings.HasPrefix(expected, "/.well-known/") {
		return actual == expected
	}
	if !strings.HasPrefix(expected, "/internal/v1/billing/") {
		expected = "/api/v1" + expected
	}
	want := strings.Split(expected, "/")
	got := strings.Split(actual, "/")
	if len(want) != len(got) {
		return false
	}
	for i, part := range want {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			if got[i] == "" || strings.ContainsAny(got[i], "{}") {
				return false
			}
		} else if part != got[i] {
			return false
		}
	}
	return true
}
func TestScopedGeneratedMissingOperations(t *testing.T) {
	cases := fixture[[]struct {
		ID, Scope  string
		GoName     string `json:"go_name"`
		Parameters map[string]any
		Body       json.RawMessage
		Status     int
		Response   json.RawMessage
	}](t, "scoped-api-cases.json")
	if len(cases) != 60 {
		t.Fatal(len(cases))
	}
	nullableFields := map[string][]string{
		"createProject":             {"description"},
		"updateProject":             {"description"},
		"createCompanyBillingTopup": {"consent_version"},
		"updateCompanyAutoRecharge": {"amount", "threshold", "consent_version"},
		"reserveBilling":            {"chat_id", "claim_token", "claim_fence"},
		"settleBilling":             {"chat_id", "claim_token", "claim_fence", "observation_id"},
		"releaseBilling":            {"chat_id", "claim_token", "claim_fence"},
	}
	// The original fixture omits these optional fields. Exercise an explicit
	// null variant through the same public typed method and strict HTTP path.
	for _, tc := range slices.Clone(cases) {
		fields := nullableFields[tc.ID]
		if len(fields) == 0 {
			continue
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(tc.Body, &body); err != nil {
			t.Fatal(err)
		}
		for _, field := range fields {
			if _, present := body[field]; present {
				t.Fatalf("%s fixture unexpectedly sets %s", tc.ID, field)
			}
			body[field] = json.RawMessage("null")
		}
		tc.Body, _ = json.Marshal(body)
		cases = append(cases, tc)
	}
	for _, tc := range cases {
		var expectedNullable map[string]json.RawMessage
		name := tc.ID
		if len(nullableFields[tc.ID]) > 0 {
			if err := json.Unmarshal(tc.Body, &expectedNullable); err != nil {
				t.Fatal(err)
			}
			if _, present := expectedNullable[nullableFields[tc.ID][0]]; present {
				name += "/explicit-null"
			} else {
				name += "/omitted"
			}
		}
		t.Run(name, func(t *testing.T) {
			calls := 0
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/auth/csrf" && tc.ID != "getAuthCsrf" {
					http.SetCookie(w, &http.Cookie{Name: "qa_session", Value: "synthetic", Path: "/"})
					fmt.Fprint(w, `{"data":{"csrf_token":"synthetic-csrf"}}`)
					return
				}
				calls++
				for _, op := range OperationInventory() {
					if op.ID == tc.ID && (r.Method != op.Method || !matchScopedWirePath(op, r.URL.EscapedPath())) {
						t.Errorf("wrong canonical wire method/path: %s %s (wanted %s %s)", r.Method, r.URL.EscapedPath(), op.Method, op.Path)
					}
				}
				if tc.Scope == "session" {
					if r.Header.Get("Authorization") != "" {
						t.Error("session bearer leak")
					}
					if r.Method != "GET" && r.Header.Get("X-CSRF-TOKEN") != "synthetic-csrf" {
						t.Error("missing csrf")
					}
				} else if r.Header.Get("Cookie") != "" || r.Header.Get("X-CSRF-TOKEN") != "" {
					t.Error("cross-scope session leak")
				}
				if tc.Scope == "internalServiceBearer" {
					if r.Header.Get("Authorization") != "Bearer synthetic-internal" {
						t.Error("wrong service auth")
					}
				} else if r.Header.Get("Authorization") != "" {
					t.Error("bearer leak")
				}
				raw, e := io.ReadAll(r.Body)
				if e != nil {
					t.Error(e)
				}
				if len(nullableFields[tc.ID]) > 0 {
					var actual map[string]json.RawMessage
					if err := json.Unmarshal(raw, &actual); err != nil {
						t.Error(err)
					}
					for _, field := range nullableFields[tc.ID] {
						want, wantPresent := expectedNullable[field]
						got, gotPresent := actual[field]
						if wantPresent != gotPresent || !bytes.Equal(want, got) {
							t.Errorf("nullable %s: got present=%v %s, want present=%v %s", field, gotPresent, got, wantPresent, want)
						}
					}
				}
				if tc.Scope == "billingServiceSignature" {
					if !strings.HasPrefix(r.URL.EscapedPath(), "/internal/v1/billing/") || r.URL.RawQuery != "" {
						t.Error("billing path")
					}
					timestamp := r.Header.Get("X-Envai-Billing-Timestamp")
					nonce := r.Header.Get("X-Envai-Billing-Nonce")
					if timestamp != "1770000000" || nonce != strings.Repeat("12", 16) || r.Header.Get("X-Envai-Billing-Audience") != "envai-billing" {
						t.Error("wrong signing metadata")
					}
					digest := sha256.Sum256(raw)
					mac := hmac.New(sha256.New, []byte(strings.Repeat("s", 32)))
					io.WriteString(mac, strings.Join([]string{"envai-billing", timestamp, nonce, r.Method, r.URL.EscapedPath(), hex.EncodeToString(digest[:])}, "\n"))
					if !hmac.Equal([]byte(r.Header.Get("X-Envai-Billing-Signature")), []byte(hex.EncodeToString(mac.Sum(nil)))) {
						t.Error("invalid exact body HMAC")
					}
				}
				if tc.ID == "receiveElevenLabsCallback" && (!bytes.Equal(raw, []byte("synthetic-byte-payload")) || r.Header.Get("Content-Type") != "application/octet-stream") {
					t.Error("binary wire changed")
				}
				if tc.ID == "receiveStripeBillingWebhook" && (!bytes.Equal(raw, tc.Body) || r.Header.Get("Content-Type") != "application/json") {
					t.Error("raw signed JSON changed")
				}
				if r.Header.Get(ContractHeader) != "" {
					w.Header().Set(ContractHeader, r.Header.Get(ContractHeader))
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.Status)
				if string(tc.Response) != "null" {
					w.Write(tc.Response)
				}
			}))
			defer ts.Close()
			cfg := Config{BaseURL: ts.URL, AllowHTTP: true}
			var client any
			switch tc.Scope {
			case "session":
				c, e := NewHumanSessionClient(cfg)
				if e != nil {
					t.Fatal(e)
				}
				if tc.ID != "getAuthCsrf" {
					if _, e = c.GetAuthCsrf(context.Background(), GetAuthCsrfParams{}); e != nil {
						t.Fatal(e)
					}
				}
				client = c
			case "public":
				c, e := NewPublicCallbackClient(cfg)
				if e != nil {
					t.Fatal(e)
				}
				client = c
			case "internalServiceBearer":
				c, e := NewInternalServiceClient(ServiceConfig{Config: cfg}, "synthetic-internal")
				if e != nil {
					t.Fatal(e)
				}
				client = c
			case "billingServiceSignature":
				c, e := NewBillingServiceClient(ServiceConfig{Config: cfg}, []byte(strings.Repeat("s", 32)))
				if e != nil {
					t.Fatal(e)
				}
				c.core.now = func() time.Time { return time.Unix(1770000000, 0) }
				c.core.random = bytes.NewReader(bytes.Repeat([]byte{0x12}, 16))
				client = c
			default:
				t.Fatal(tc.Scope)
			}
			m := reflect.ValueOf(client).MethodByName(tc.GoName)
			if !m.IsValid() {
				t.Fatal("missing method", tc.GoName)
			}
			req := reflect.New(m.Type().In(1)).Elem()
			for k, v := range tc.Parameters {
				f := req.FieldByName(k)
				if !f.IsValid() {
					t.Fatal(k)
				}
				b, _ := json.Marshal(v)
				if e := json.Unmarshal(b, f.Addr().Interface()); e != nil {
					t.Fatal(e)
				}
			}
			if b := req.FieldByName("Body"); b.IsValid() && string(tc.Body) != "null" {
				if b.Type() == reflect.TypeOf([]byte{}) {
					data := []byte(tc.Body)
					if tc.ID == "receiveElevenLabsCallback" {
						var v string
						if e := json.Unmarshal(tc.Body, &v); e != nil {
							t.Fatal(e)
						}
						data = []byte(v)
					}
					b.SetBytes(data)
				} else if e := json.Unmarshal(tc.Body, b.Addr().Interface()); e != nil {
					t.Fatal(e)
				}
			}
			res := m.Call([]reflect.Value{reflect.ValueOf(context.Background()), req})
			last := res[len(res)-1]
			if !last.IsNil() {
				t.Fatalf("wire rejected: %v; status=%d calls=%d", last.Interface(), tc.Status, calls)
			}
			if calls != 1 {
				t.Fatal("call count", calls)
			}
		})
	}
}
func TestScopedCredentialBoundaries(t *testing.T) {
	hit := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit++; http.Error(w, "unwanted", 500) }))
	defer ts.Close()
	cfg := Config{BaseURL: ts.URL, AllowHTTP: true}
	human, e := NewHumanSessionClient(cfg)
	if e != nil {
		t.Fatal(e)
	}
	public, e := NewPublicCallbackClient(cfg)
	if e != nil {
		t.Fatal(e)
	}
	internal, e := NewInternalServiceClient(ServiceConfig{Config: cfg}, "synthetic-internal")
	if e != nil {
		t.Fatal(e)
	}
	billing, e := NewBillingServiceClient(ServiceConfig{Config: cfg}, []byte(strings.Repeat("s", 32)))
	if e != nil {
		t.Fatal(e)
	}
	project, e := New(Config{BaseURL: ts.URL, AllowHTTP: true, APIKey: "fixture"})
	if e != nil {
		t.Fatal(e)
	}
	if len(OperationInventory()) != 151 || len(project.OperationIDs()) != 94 || len(human.OperationIDs()) != 100 || len(public.OperationIDs()) != 9 || len(internal.OperationIDs()) != 2 || len(billing.OperationIDs()) != 4 {
		t.Fatal("scope inventory")
	}
	for _, op := range OperationInventory() {
		for scope, c := range map[string]*scopedClient{"session": human.core, "public": public.core, "internalServiceBearer": internal.core, "billingServiceSignature": billing.core} {
			if !slices.Contains(op.Scopes, scope) {
				if _, e := c.do(context.Background(), op.ID, nil, nil, "application/json"); e == nil {
					t.Fatal("cross scope admitted", op.ID, scope)
				}
			}
		}
	}
	if _, e := human.CreateImageGeneration(context.Background(), CreateImageGenerationParams{}); e == nil {
		t.Fatal("paid operation admitted")
	}
	if _, e := human.UploadImage(context.Background(), UploadImageParams{}); e == nil {
		t.Fatal("paid upload admitted")
	}
	if _, e := human.Login(context.Background(), LoginParams{Body: LoginRequest{Email: "qa@example.invalid", Password: "synthetic"}}); e == nil {
		t.Fatal("missing csrf admitted")
	}
	if _, e := NewInternalServiceClient(ServiceConfig{Config: cfg}, "envai_sk_synthetic"); e == nil {
		t.Fatal("project token accepted")
	}
	if _, e := NewPublicCallbackClient(Config{BaseURL: ts.URL, AllowHTTP: true, APIKey: "fixture"}); e == nil {
		t.Fatal("public project key accepted")
	}
	if _, e := NewHumanSessionClient(Config{BaseURL: "http://example.invalid", AllowHTTP: true}); e == nil {
		t.Fatal("human insecure origin")
	}
	if _, e := NewBillingServiceClient(ServiceConfig{Config: Config{BaseURL: "http://example.invalid", AllowHTTP: true}, AllowTrustedPrivateHTTP: true}, []byte(strings.Repeat("s", 32))); e == nil {
		t.Fatal("untrusted private opt-in")
	}
	if _, e := NewInternalServiceClient(ServiceConfig{Config: Config{BaseURL: "http://control-plane"}, AllowTrustedPrivateHTTP: true}, "synthetic-internal"); e != nil {
		t.Fatal(e)
	}
	if _, e := public.ReceiveStripeBillingWebhook(context.Background(), ReceiveStripeBillingWebhookParams{StripeSignature: "synthetic", Body: nil}); e == nil {
		t.Fatal("nil callback admitted")
	}
	if hit != 0 {
		t.Fatal("forbidden request escaped", hit)
	}
}
func TestScopedRedirectAndSessionRotation(t *testing.T) {
	leaked := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked++; w.WriteHeader(200) }))
	defer target.Close()
	attempts := 0
	csrf := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/csrf":
			csrf++
			http.SetCookie(w, &http.Cookie{Name: "qa_session", Value: strconv.Itoa(csrf), Path: "/"})
			fmt.Fprintf(w, `{"data":{"csrf_token":"csrf%d"}}`, csrf)
		case "/api/v1/auth/login":
			attempts++
			if r.Header.Get("X-CSRF-TOKEN") != "csrf1" || r.Header.Get("Cookie") != "qa_session=1" {
				t.Error("login wrong credentials")
			}
			http.Redirect(w, r, target.URL, 307)
		default:
			t.Error("unexpected path", r.URL.Path)
		}
	}))
	defer ts.Close()
	human, e := NewHumanSessionClient(Config{BaseURL: ts.URL, AllowHTTP: true})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = human.GetAuthCsrf(context.Background(), GetAuthCsrfParams{}); e != nil {
		t.Fatal(e)
	}
	request := LoginParams{Body: LoginRequest{Email: "qa@example.invalid", Password: "synthetic"}}
	if _, e = human.Login(context.Background(), request); e == nil {
		t.Fatal("redirect accepted")
	}
	if _, e = human.Login(context.Background(), request); e == nil {
		t.Fatal("stale csrf reused")
	}
	if leaked != 0 || attempts != 1 || csrf != 1 {
		t.Fatal(leaked, attempts, csrf)
	}
}
