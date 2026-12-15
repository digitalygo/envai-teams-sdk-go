package envai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestGetImageGenerationEncryptionOptIn(t *testing.T) {
	for _, tc := range []struct {
		name      string
		opt       Optional[string]
		wantQuery string
		status    int
	}{
		{name: "default omits query", status: http.StatusOK},
		{name: "opt in sends literal one", opt: Present("1"), wantQuery: "require_encryption=1", status: http.StatusOK},
		{name: "unavailable encryption remains not found", opt: Present("1"), wantQuery: "require_encryption=1", status: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v1/images/generations/igr_01M8HCC63S2QVKS3T20RTV9R4J" || r.URL.RawQuery != tc.wantQuery {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
				}
				if tc.status == http.StatusNotFound {
					w.WriteHeader(tc.status)
					fmt.Fprint(w, `{"error":{"code":"not_found","message":"Not found"}}`)
					return
				}
				fmt.Fprint(w, `{"data":{"id":"igr_01M8HCC63S2QVKS3T20RTV9R4J","status":"succeeded"}}`)
			})
			got, err := c.GetImageGeneration(context.Background(), GetImageGenerationParams{
				Record:            "igr_01M8HCC63S2QVKS3T20RTV9R4J",
				RequireEncryption: tc.opt,
			})
			if tc.status == http.StatusNotFound {
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
					t.Fatalf("want APIError with HTTP 404, got %v", err)
				}
				return
			}
			if err != nil || got.Status != "succeeded" {
				t.Fatalf("want successful record, got %+v, %v", got, err)
			}
		})
	}
}
