//go:build go1.25

package envai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// The clock advances only once the public waiter blocks in its interval or
// retry delay. A transport that ignores cancellation records every dispatch.
func TestJobWaiterStopsBetweenReads(t *testing.T) {
	for _, mode := range []string{"independent", "delegated"} {
		for _, phase := range []string{"entry", "interval", "capability_retry", "task_retry"} {
			for _, stop := range []error{context.Canceled, context.DeadlineExceeded} {
				t.Run(mode+"/"+phase+"/"+stop.Error(), func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						checkStoppedJobWait(t, mode, phase, stop)
					})
				})
			}
		}
	}
}

func checkStoppedJobWait(t *testing.T, mode, phase string, stop error) {
	const budget = time.Second
	start := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	elapsed := budget
	if phase == "entry" {
		elapsed = 0
		if stop == context.Canceled {
			cancel()
		} else {
			var expire context.CancelFunc
			ctx, expire = context.WithDeadline(ctx, start)
			defer expire()
		}
	} else if stop == context.Canceled {
		elapsed = budget / 2
		time.AfterFunc(elapsed, cancel)
	}
	var calls []string
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if deadline, ok := r.Context().Deadline(); !ok || !deadline.Equal(start.Add(budget)) || r.Context().Err() != nil || !time.Now().Before(deadline) {
			t.Fatalf("dispatch outside original budget: %v", calls)
		}
		if len(calls) == 1 && phase != "capability_retry" {
			return jsonResponse(200, jobCapabilities(`"independent_jobs","delegated_job_lifecycle"`)), nil
		}
		if phase != "interval" {
			return jsonResponse(503, `{}`), nil
		}
		origin := ""
		if mode == "delegated" {
			origin = "origin"
		}
		return jsonResponse(200, fmt.Sprintf(`{"task_id":"task","target_chat_id":"chat","origin_turn_id":%q,"status":"running"}`, origin)), nil
	})
	c, err := New(Config{BaseURL: "http://127.0.0.1:1/api/v1", APIKey: "fixture-key", AllowHTTP: true, NativeTasks: true, HTTPClient: &http.Client{Transport: transport}, RetryAttempts: 1, RetryDelay: 2 * budget})
	if err != nil {
		t.Fatal(err)
	}
	options := PollOptions{Interval: 2 * budget, Timeout: budget}
	var task NativeTask
	if mode == "independent" {
		task, err = c.WaitIndependentJob(ctx, "chat", "task", options)
	} else {
		identity := DelegatedJobIdentity{Receipt: NativeDelegationReceipt{TaskID: "task", TargetChatID: "chat"}}
		task, err = c.ResumeDelegatedJob(ctx, "chat", "task", identity, options)
	}
	want := "GET /api/v1/atp/v3/capabilities"
	if phase == "entry" {
		want = ""
	} else if phase != "capability_retry" {
		want += ",GET /api/v1/atp/v3/chats/chat/tasks/task"
	}
	if strings.Join(calls, ",") != want || !errors.Is(err, stop) || task != (NativeTask{}) || time.Since(start) != elapsed {
		t.Fatalf("calls=%v task=%+v err=%v elapsed=%v, want %s and %v after %v", calls, task, err, time.Since(start), want, stop, elapsed)
	}
}
