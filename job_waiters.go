package envai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"
)

// Check the absolute boundary too: the timer may not have closed Done yet.
func jobWaitStop(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	return nil
}

type jobWaitKey struct{}

// Keep the original wait budget visible to each HTTP attempt, independently
// of the shorter per-request timeout. Only grant the task gate after success.
func (c *Client) negotiateJobWait(ctx context.Context, feature string) (context.Context, error) {
	if err := jobWaitStop(ctx); err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, jobWaitKey{}, ctx)
	err := c.requireFeatures(ctx, feature)
	if stop := jobWaitStop(ctx); stop != nil {
		return nil, stop
	}
	if err != nil {
		return nil, err
	}
	return withTaskReadGate(ctx, feature), nil
}

// DelegatedJobIdentity carries what a caller knows about a delegated job when it
// resumes a wait. Receipt is required and is the authority for the delegated
// target chat; Request is optional and, when present, makes the snapshot origin
// turn an enforced expectation. Without the original request the origin turn is
// not a known expectation and is never invented.
type DelegatedJobIdentity struct {
	Receipt NativeDelegationReceipt
	Request *NativeDelegationRequest
}

// WaitIndependentJob observes an independent job until it reaches a production
// terminal status. It negotiates independent_jobs only and never requires
// detached_background, reads the task on the execution chat and requires the
// snapshot to confirm the requested task, the execution chat as target and an
// explicitly present empty origin turn. A deadline or a caller cancellation
// leaves the outcome unknown and never sends a remote cancellation. A terminal
// snapshot observed at or after the deadline stays a timeout: the deadline owns
// the outcome.
func (c *Client) WaitIndependentJob(ctx context.Context, chatID, taskID string, options PollOptions) (NativeTask, error) {
	if chatID == "" || taskID == "" {
		return NativeTask{}, errors.New("envai: independent job wait requires an execution chat and a task id")
	}
	ctx, cancel, err := options.bounded(ctx)
	if err != nil {
		return NativeTask{}, err
	}
	defer cancel()
	ctx, err = c.negotiateJobWait(ctx, "independent_jobs")
	if err != nil {
		return NativeTask{}, err
	}
	for {
		raw, err := c.readTaskSnapshot(ctx, chatID, taskID)
		if err != nil {
			return NativeTask{}, err
		}
		task, fields, err := decodeTaskSnapshot(raw)
		if err != nil {
			return NativeTask{}, err
		}
		if !fields.taskPresent || task.TaskID != taskID || !fields.targetPresent || task.TargetChatID != chatID || (fields.originPresent && task.OriginTurnID != "") {
			return NativeTask{}, &ProtocolError{"independent job snapshot changed execution identity"}
		}
		if !fields.originPresent {
			return NativeTask{}, &ProtocolError{"origin_turn_id must be present and empty"}
		}
		switch task.Status {
		case TaskCompleted, TaskFailed, TaskCancelled:
			if err = jobWaitStop(ctx); err != nil {
				return NativeTask{}, err
			}
			if err = validateTaskSnapshot(raw); err != nil {
				return NativeTask{}, err
			}
			return task, nil
		case TaskRunning:
			if err = validateTaskSnapshot(raw); err != nil {
				return NativeTask{}, err
			}
		default:
			return NativeTask{}, &ProtocolError{"unknown task status"}
		}
		if err = wait(ctx, options.Interval); err != nil {
			return NativeTask{}, err
		}
	}
}

// ResumeDelegatedJob waits for a delegated job that was already admitted. It
// negotiates delegated_job_lifecycle only, keeps the existing WaitTask path
// untouched and adds the identity rules of the delegated lifecycle: the snapshot
// task must match, an omitted snapshot target is accepted because the receipt
// already fixes it, a conflicting snapshot target is an identity failure, and
// the origin must be nonempty and match any retained request. A
// deadline or a caller cancellation leaves the outcome unknown and never sends a
// remote cancellation. A terminal snapshot observed at or after the deadline
// stays a timeout: the deadline owns the outcome.
func (c *Client) ResumeDelegatedJob(ctx context.Context, chatID, taskID string, identity DelegatedJobIdentity, options PollOptions) (NativeTask, error) {
	if chatID == "" || taskID == "" {
		return NativeTask{}, errors.New("envai: delegated job resume requires a chat and a task id")
	}
	if identity.Receipt.TaskID == "" || identity.Receipt.TargetChatID == "" {
		return NativeTask{}, errors.New("envai: delegated job resume requires the receipt task and target chat")
	}
	if identity.Receipt.TaskID != taskID {
		return NativeTask{}, errors.New("envai: delegated job receipt does not match the requested task")
	}
	ctx, cancel, err := options.bounded(ctx)
	if err != nil {
		return NativeTask{}, err
	}
	defer cancel()
	ctx, err = c.negotiateJobWait(ctx, "delegated_job_lifecycle")
	if err != nil {
		return NativeTask{}, err
	}
	for {
		raw, err := c.readTaskSnapshot(ctx, chatID, taskID)
		if err != nil {
			return NativeTask{}, err
		}
		task, fields, err := decodeTaskSnapshot(raw)
		if err != nil {
			return NativeTask{}, err
		}
		if !fields.taskPresent || task.TaskID != taskID {
			return NativeTask{}, &ProtocolError{"task snapshot changed delegated job identity"}
		}
		if fields.targetPresent && task.TargetChatID != identity.Receipt.TargetChatID {
			return NativeTask{}, &ProtocolError{"task snapshot changed delegated job identity"}
		}
		if task.OriginTurnID == "" || (identity.Request != nil && task.OriginTurnID != identity.Request.OriginTurnID) {
			return NativeTask{}, &ProtocolError{"task snapshot changed delegated job identity"}
		}
		switch task.Status {
		case TaskCompleted, TaskFailed, TaskCancelled:
			if err = jobWaitStop(ctx); err != nil {
				return NativeTask{}, err
			}
			if err = validateTaskSnapshot(raw); err != nil {
				return NativeTask{}, err
			}
			return task, nil
		case TaskRunning:
			if err = validateTaskSnapshot(raw); err != nil {
				return NativeTask{}, err
			}
		default:
			return NativeTask{}, &ProtocolError{"unknown task status"}
		}
		if err = wait(ctx, options.Interval); err != nil {
			return NativeTask{}, err
		}
	}
}

type taskReadGateKey struct{}

// withTaskReadGate marks a context whose detached task capability gate was
// already negotiated by the caller for exactly this read. Only the job waiters
// set it, immediately after negotiating their own capability.
func withTaskReadGate(ctx context.Context, capability string) context.Context {
	return context.WithValue(ctx, taskReadGateKey{}, capability)
}

func taskReadGate(ctx context.Context) string {
	gate, _ := ctx.Value(taskReadGateKey{}).(string)
	return gate
}

// readTaskSnapshot performs the detached task GET under the gate the caller
// already negotiated and returns the raw snapshot so a waiter can report the
// precise identity or status violation before the contract schema is applied.
func (c *Client) readTaskSnapshot(ctx context.Context, chatID, taskID string) ([]byte, error) {
	if err := jobWaitStop(ctx); err != nil {
		return nil, err
	}
	requestCtx, cancel := context.WithTimeout(ctx, c.config.RequestTimeout)
	defer cancel()
	resp, err := c.do(requestCtx, "getDetachedTask", map[string]any{"chat_id": chatID, "task_id": taskID}, nil, "application/json")
	if stop := jobWaitStop(ctx); stop != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, stop
	}
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, c.config.MaxResponseBytes+1))
	resp.Body.Close()
	if stop := jobWaitStop(ctx); stop != nil {
		return nil, stop
	}
	if err != nil {
		return nil, transportFailure("getDetachedTask", err)
	}
	if int64(len(b)) > c.config.MaxResponseBytes {
		return nil, errors.New("envai: response exceeds configured limit")
	}
	if c.config.StrictValidation {
		if err = c.validateStrictResponse(c.operations["getDetachedTask"], resp.StatusCode, b); err != nil {
			return nil, err
		}
	}
	return b, nil
}

type taskSnapshotFields struct {
	taskPresent   bool
	originPresent bool
	targetPresent bool
}

// decodeTaskSnapshot hydrates the snapshot and records which identity fields
// the server actually sent: an omitted field is not the same as an empty one.
// Every field is read from its exact canonical key only. Go's struct decoding
// also matches keys case-insensitively, so a case-variant additive field must
// never hydrate (or override) an identity or status value; ordinary additive
// fields are ignored instead.
func decodeTaskSnapshot(b []byte) (NativeTask, taskSnapshotFields, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil || fields == nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	exact := func(key string) (string, error) {
		raw, ok := fields[key]
		if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return "", nil
		}
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return "", err
		}
		return value, nil
	}
	var task NativeTask
	var err error
	if task.TaskID, err = exact("task_id"); err != nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	if task.OriginTurnID, err = exact("origin_turn_id"); err != nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	var status string
	if status, err = exact("status"); err != nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	task.Status = TaskStatus(status)
	if task.ParentTaskID, err = exact("parent_task_id"); err != nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	if task.TargetChatID, err = exact("target_chat_id"); err != nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	if task.Output, err = exact("output"); err != nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	if task.Error, err = exact("error"); err != nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	if task.DeliveryError, err = exact("delivery_error"); err != nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	if task.ResultTurnID, err = exact("result_turn_id"); err != nil {
		return NativeTask{}, taskSnapshotFields{}, &ProtocolError{"invalid native response"}
	}
	_, taskPresent := fields["task_id"]
	_, originPresent := fields["origin_turn_id"]
	_, targetPresent := fields["target_chat_id"]
	return task, taskSnapshotFields{taskPresent: taskPresent, originPresent: originPresent, targetPresent: targetPresent}, nil
}

func validateTaskSnapshot(b []byte) error {
	if err := validateDefinition("openapi.json", "DetachedTaskSnapshot", b); err != nil {
		return &ProtocolError{Reason: "invalid native response: " + err.Error()}
	}
	return nil
}
