package envai

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestScopedCookieOwnershipAndExactRawCallback(t *testing.T) {
	ctx := context.Background()
	ambient, _ := cookiejar.New(nil)
	var csrf, login, models, hooks int
	original := []byte("{ \"status\" : \"synthetic\", \"output\" : [] }\n")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || strings.Contains(r.Header.Get("Cookie"), "ambient=") {
			t.Error("ambient credential escaped")
		}
		switch r.URL.Path {
		case "/api/v1/auth/csrf":
			csrf++
			http.SetCookie(w, &http.Cookie{Name: "session", Value: fmt.Sprintf("qa%d", csrf), Path: "/api/v1/"})
			http.SetCookie(w, &http.Cookie{Name: "wrongpath", Value: "synthetic", Path: "/outside/"})
			http.SetCookie(w, &http.Cookie{Name: "expired", Value: "synthetic", Path: "/", MaxAge: -1})
			fmt.Fprintf(w, `{"data":{"csrf_token":"csrf%d"}}`, csrf)
		case "/api/v1/auth/login":
			login++
			if r.Header.Get("X-CSRF-TOKEN") != "csrf1" || r.Header.Get("Cookie") != "session=qa1" {
				t.Error("unexpected initial session")
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "authenticated", Path: "/api/v1/"})
			fmt.Fprint(w, `{"data":{"id":"usr_synthetic","name":"Synthetic","email":"qa@example.invalid","email_verified":false,"email_verified_at":null,"is_super_admin":false}}`)
		case "/api/v1/models":
			models++
			if r.Header.Get("Cookie") != "session=authenticated" || r.Header.Get("X-CSRF-TOKEN") != "" {
				t.Error("wrong rotated cookie on safe read")
			}
			fmt.Fprint(w, `{"object":"list","data":[],"defaults":{"orchestrator":null,"subagent":null}}`)
		default:
			if !strings.HasSuffix(r.URL.Path, "/replicate") {
				t.Error("unexpected callback path", r.URL.Path)
			}
			hooks++
			data, _ := io.ReadAll(r.Body)
			if !bytes.Equal(data, original) || r.Header.Get("webhook-signature") != "synthetic-signature" || r.Header.Get("Cookie") != "" || r.Header.Get("X-CSRF-TOKEN") != "" {
				t.Error("raw callback changed or session leaked")
			}
			fmt.Fprint(w, `{"status":"ok"}`)
		}
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	ambient.SetCookies(u, []*http.Cookie{{Name: "ambient", Value: "synthetic", Path: "/"}})
	cfg := Config{BaseURL: ts.URL, AllowHTTP: true, HTTPClient: &http.Client{Jar: ambient}}
	human, e := NewHumanSessionClient(cfg)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = human.GetAuthCsrf(ctx, GetAuthCsrfParams{}); e != nil {
		t.Fatal(e)
	}
	req := LoginParams{Body: LoginRequest{Email: "qa@example.invalid", Password: "synthetic"}}
	if _, e = human.Login(ctx, req); e != nil {
		t.Fatal(e)
	}
	if _, e = human.Login(ctx, req); e == nil {
		t.Fatal("stale csrf after successful login")
	}
	got, e := human.ListModels(ctx, ListModelsParams{})
	if e != nil {
		t.Fatal(e)
	}
	if got.Defaults.Orchestrator != nil || got.Defaults.Subagent != nil {
		t.Fatal("null defaults changed")
	}
	public, e := NewPublicCallbackClient(cfg)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = public.HandleProviderWebhook(ctx, HandleProviderWebhookRawParams{Provider: "replicate", WebhookSignature: Present("synthetic-signature"), Body: original}); e != nil {
		t.Fatal(e)
	}
	if csrf != 1 || login != 1 || models != 1 || hooks != 1 {
		t.Fatal(csrf, login, models, hooks)
	}
}
