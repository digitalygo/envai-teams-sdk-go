# Independent jobs and finite choices

The canonical contract is pinned to `digitalygo/envai-teams` at `942e61b745914617d2c146ace2a4b311850729f7`. Enable the existing native task option explicitly; its default remains false. The client sends and verifies `X-Envai-Extensions: native-tasks-v1`.

Independent jobs require `independent_jobs`. Start a job with workspace ID, stable request ID, prompt and optional strict model policy. The receipt turn ID identifies the initial coordinator only. Keep the execution chat event stream open for signed client tools until the task becomes terminal; read the full task output and final `result_turn_id`. Independent root tasks retain the required `origin_turn_id` field with an empty string. Task lookup rejects that representation unless the server advertises `independent_jobs`. Missing resident tasks after a restart do not prove that paid work did not run.

Finite choice classification requires `finite_choice_classification`. Supply a stable request ID, non-null JSON context, question and 2 to 32 unique labeled choices with descriptions. The response includes the exact selected label, model and invocation ID. The SDK rejects a label outside the submitted set or a mismatched request ID. Classification and job POSTs are never automatically retried, including ambiguous server failures. Classifier request IDs have durable duplicate rejection (HTTP 409), including after restart; independent job and delivery deduplication instead retains the same-ID receipt only while the resident chat state survives. A lost receipt or restart never authorizes a blind replay.

Deliveries with an omitted or empty origin require `originless_deliveries`. The delivery request supports optional `strict_model`; a referenced strict origin cannot be downgraded by false. Existing callers with an origin remain compatible. Exact capability checks occur before mutations. Strict resolution does not imply provider alias equality or attest to live model availability.

Go entry points are `StartIndependentJob`, `ClassifyChoice`, `GetTask` and `SubmitDelivery`. `NativeDeliveryRequest.OriginTurnID` stays a string for source compatibility; an empty value is omitted on the wire.

## Waiting for a job

`WaitIndependentJob` is the dedicated independent waiter. It negotiates `independent_jobs` only, never `detached_background`, and reads the task on the execution chat. Every snapshot must confirm the requested task, the execution chat as `target_chat_id` and an explicitly present empty `origin_turn_id`; an omitted target or origin is an identity failure, not an empty value. Only `completed`, `failed` and `cancelled` are production terminal outcomes; any other status is a protocol error. An unknown task stays the server's `task_unknown` API error and is never mapped to a status. A deadline or a caller cancellation leaves the outcome unknown and never sends a remote cancellation.

`ResumeDelegatedJob` waits for an already admitted delegated job. It negotiates `delegated_job_lifecycle` only. The receipt is the authority for the delegated target chat: an omitted snapshot `target_chat_id` is accepted, a conflicting one is an identity failure. Every snapshot must include a nonempty `origin_turn_id`, even when resuming from a receipt alone. If you supply the original `NativeDelegationRequest`, the origin must also match it exactly. The existing `WaitTask` entry point is unchanged.

```go
task, err := client.WaitIndependentJob(ctx, chatID, receipt.TaskID, envai.PollOptions{Interval: time.Second, Timeout: 10 * time.Minute})
task, err = client.ResumeDelegatedJob(ctx, originChatID, receipt.TaskID, envai.DelegatedJobIdentity{Receipt: receipt, Request: &request}, envai.PollOptions{Interval: time.Second, Timeout: 10 * time.Minute})
```

The generic `GetTask` keeps its `detached_background` gate and its post-response `independent_jobs` safeguard for an empty origin; only the two waiters read under their own negotiated capability. The shared lifecycle model and its checker live in `tools/waiter-model`.

The waiter deadline owns the outcome. A terminal snapshot that is observed at or after the deadline never becomes a terminal result: the wait ends with the timeout category, the outcome stays unknown and no remote cancellation is sent.
