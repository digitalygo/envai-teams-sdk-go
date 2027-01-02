# Envai Teams Go SDK
[Opt-in ATP v3 PII protection](docs/anonymization.md) requires the matching Teams gateway.

> Contract 3 migration: ATP and Wiki/source requests now negotiate version 3 automatically. Cost fields are nullable pointers; old-server mutations fail closed. See [migration](docs/contract3-migration.md) and [Wiki lifecycle and durable webhooks](docs/wiki.md).

Typed Go client for the Envai Teams HTTP API and Agent Team Protocol (ATP v3, with strict historical v2 replay). Requires Go 1.25 or newer. Use a supported, security-patched Go release in production.

The existing published baseline is [`v1.0.0`](https://github.com/digitalygo/envai-teams-sdk-go/releases/tag/v1.0.0). This source checkout adds the certified protected-context and tool PII protocol for the next release. Pin a reviewed commit for the new features until the release is available.

Includes named, typed methods covering the scoped **152-operation effective contract** across independent credential scopes (95 project operations, 92 callable plus 3 unsupported API-key stubs), **42 typed ATP events**, SSE streaming, turn helpers, and opt-in signed client tools. No local filesystem or shell handlers are installed.

> [!note]
> The new protected-context route and tool-field policy are implemented in this source checkout, not the previously published v1.0.0 baseline. See [protected context and field-level PII](docs/protected-context.md) for the corresponding Teams contract and feature requirements.

- [Getting started and configuration](https://github.com/digitalygo/envai-teams-sdk-go/blob/main/docs/getting-started.md)
- [Definitions compiler, reconciliation and CLI](docs/definitions.md)
- [HTTP API reference](https://github.com/digitalygo/envai-teams-sdk-go/blob/main/docs/api-reference.md) (the repository copy, [docs/api-reference.md](docs/api-reference.md), also covers the unreleased project operations)
- [Streaming, recovery, and errors](https://github.com/digitalygo/envai-teams-sdk-go/blob/main/docs/streaming.md)
- [Client-tool safety and deployment](https://github.com/digitalygo/envai-teams-sdk-go/blob/main/docs/client-tools.md)
- [Runnable quickstart](https://github.com/digitalygo/envai-teams-sdk-go/blob/main/examples/quickstart/main.go) and [echo handler](https://github.com/digitalygo/envai-teams-sdk-go/blob/main/examples/echo/main.go)

## Use

Install the published Go module inside your application module:

```sh
go get github.com/digitalygo/envai-teams-sdk-go@v1.0.0
```

The tagged module is available through the public Go module proxy. Commit `go.mod` and `go.sum` to preserve the selected version. For unreleased changes, explicitly select a reviewed commit SHA instead. Configure `ENVAI_BASE_URL`, `ENVAI_API_KEY`, and an existing `ENVAI_TEAM_ID` before using the complete [quickstart](https://github.com/digitalygo/envai-teams-sdk-go/blob/main/examples/quickstart/main.go). It creates a workspace and chat and starts a billable turn. The following is a fragment inside a function with a `ctx`, an `envai` import, and an `os` import:

```go
client, err := envai.New(envai.Config{
    BaseURL: "https://your-envai.example/api/v1",
    APIKey: os.Getenv("ENVAI_API_KEY"),
})
if err != nil { return err }

workspace, err := client.CreateWorkspace(ctx, envai.CreateWorkspaceParams{
    Body: envai.WorkspaceCreateRequest{Name: "Research"},
})
if err != nil { return err }
chat, err := client.CreateChat(ctx, envai.CreateChatParams{
    WorkspaceID: workspace.ID,
    Body: envai.ChatCreateRequest{TeamID: os.Getenv("ENVAI_TEAM_ID")},
})
```

An origin-only base URL is normalized to `/api/v1`. HTTPS is required unless `AllowHTTP` is explicitly enabled for development. Public JWKS is derived from the API origin; `JWKSURL` can explicitly select a different trusted HTTPS control-plane origin and never receives the bearer token. Redirects are not followed.

The API methods match operation IDs (`sendChatMessage` → `SendChatMessage`, `getJwks` → `GetJWKS`). Each accepts `context.Context` and a named `...Params` struct. Resource `data` wrappers are unwrapped, while paginated completion results preserve `Data`, `Links`, and `Meta`. Binary operations return a `Download`; always close it. Multipart uploads use explicit `[]MultipartPart`; the SDK never reads a local path automatically.

Models preserve absence separately from explicit null through `Optional[T]`:

```go
request := envai.WorkspaceUpdateRequest{
    Name: envai.Present("New name"),
}
```

Use `envai.Null[T]()` only for fields whose server schema permits null. Unset optionals are omitted. Flexible schema/metadata/union fields use `json.RawMessage` or a typed JSON map rather than forcing a misleading shape. Unknown REST fields are ignored by typed decoding; events retain their complete original `Raw` bytes.

## Streaming and turns

```go
result, err := client.RunTurn(ctx, chat.ID, "Summarize the project", envai.TurnOptions{
    Stream: envai.StreamOptions{MaxReconnects: 2},
    OnEvent: func(event envai.Event) error {
        payload, err := event.TypedPayload()
        if err != nil { return err }
        _ = payload
        return nil
    },
})
```

`RunTurn` opens SSE, waits for a live `ping`, sends the message, correlates the returned turn ID and requires `turn.completed`, `turn.cancelled`, or `turn.failed`. It returns the terminal event, orchestrator text and last sequence. A failed or cancelled terminal is returned as that terminal; inspect `result.Terminal.Type`. Transport termination without a terminal is an error. `OnEvent` receives events of the accepted turn only. Typed payloads cover all 39 declared types, with raw preservation for future types.

Low-level methods remain available: `Events`, `Next`, `Cursor`, `Close`, `SendChatMessage`, and `CancelChatTurn`. Closing a local stream cancels its local network I/O; it does not cancel the remote turn. Remote cancellation requires `CancelChatTurn`, followed by observing `turn.cancelled`.

A stream rejects simultaneous readers. Its cursor is safe to inspect concurrently. `ping` has sequence zero and does not move the cursor. Replay duplicates are skipped; an upward sequence gap triggers bounded recovery and an unrecoverable gap raises `ReplayGapError`. Reconnect is opt-in through `MaxReconnects`; the budget applies to the stream's lifetime. `After` checkpoints are only best-effort within the same resident server runtime.

## Per-turn model selection

Set `TurnOptions.Model` (or `ChatMessageRequest.Model` for `SendChatMessage`) with `envai.Present("<id>")` to pin the root model for that turn only. Use an exact, case-sensitive `id` from `GET /models`; leave it unset for the normal cascade. `Selectable == false` is guidance, not a client-side gate. See [per-turn model selection](docs/model-selection.md) for errors, idempotency and limits.

```go
result, err := client.RunTurn(ctx, chat.ID, "Summarize the project", envai.TurnOptions{
    Model: envai.Present("vendor/model-id"),
})
```

## Client tools

1. Implement handlers in your application and register them explicitly with `NewRegistry`.
2. Register their definitions using `CreateUserTool` (or existing deployment tooling).
3. Enable the tool name in the intended remote agent's `external_tools_enabled` list.
4. Provide a call store and a stable account/deployment namespace, then pass the runner to `RunTurn`.

`examples/echo` demonstrates a complete harmless handler. It does not automatically register or modify remote resources. Run it only after configuring a chat/team with the `echo` tool. Required environment variables: `ENVAI_BASE_URL`, `ENVAI_API_KEY`, `ENVAI_CHAT_ID`, `ENVAI_STATE_DIR`, `ENVAI_ACCOUNT_SCOPE`.

```go
store, err := envai.NewFileCallStore("./private-call-state")
if err != nil { return err }
runner, err := envai.NewToolRunner(client, registry, store, envai.RunnerOptions{
    Namespace: "stable-account-id:production",
    MaxConcurrent: 4,
})
```

The runner validates the ATP envelope, expected chat, client-tool kind, Ed25519 signature and RFC 8785 canonical arguments before accessing a handler. JWKS is cached; an unknown key ID refreshes once for that verification. Handlers receive the same canonicalized owned JSON bytes that were verified, including RFC 8785 binary64 number semantics. Integers beyond the safe range may be rounded; use strings when exact large integer values are required. Local JSON Schema validation includes nested constraints and honors declared Draft 4, Draft 6, Draft 7, 2019-09 and 2020-12 schemas (2020-12 by default). External schema references are disabled. Optional `Authorize` adds application policy before execution; handler arguments and outputs are not logged.

A valid signature authenticates `call_id`, tool name, and arguments. It does **not** sign the chat/turn/account envelope or prove freshness. Only feed a runner events from your trusted, authenticated stream. `RunTurn` restricts tool handling to the accepted turn and records the entire buffered replay’s result/terminal barriers before executing pending requests. Applications manually replaying historical requests must reconcile their status before execution.

`FileCallStore` atomically claims a call before side effects using a private directory and durable fsync/rename. Existing records, including corrupt/unfinished records, are never automatically reclaimed. Malformed state is rejected before updates, including result/terminal observations; the original bytes are preserved for manual reconciliation. A directory with no state file remains an ambiguous claim and is not repaired automatically. This fails closed after a crash. Keep the directory and its namespace stable across process restarts and API-key rotation. Separate accounts/deployments must use separate namespaces. Do not delete state to recover a stalled call without first reconciling its side effect. The local filesystem must support atomic mkdir/rename and fsync; network filesystems are not supported by this implementation. Multi-host consumers should implement `CallStore` against a shared transactional database. `MemoryCallStore` is explicitly non-durable and intended for tests.

Bounded handlers receive a cancellable context. The local deadline includes signature verification and authorization time and reserves a submission margin. Terminal/tool-result events cancel matching active handlers and persist duplicate-prevention records even when observed before the request. Low-level callers must check errors from `Observe` / `ObserveContext`; a failed persistent write requires reconciliation. Go cannot forcibly stop a handler that ignores its context; such a handler retains its concurrency slot until it returns. For consequential effects, application-level idempotency keyed by `CallID`, transactions, or reconciliation is still required. No exactly-once guarantee is made.

The server output limit is 128 KiB UTF-8. Strings are sent unchanged; `JSONResult` serializes structured values once. Unknown tools, denied authorization, schema violations, handler failures, busy slots, invalid UTF-8, empty or oversized output produce sanitized controlled errors. Although the schema lacks `minLength`, the current API rejects empty output; the runner emits `empty_output` rather than an invalid submission. Ambiguous network delivery is recorded and never blindly retried. A 409 `tool_already_resolved` records resolved state but is still surfaced as the HTTP error; it does not prove which client supplied the accepted output.

## Known server limitations

- Replay is best-effort within the same resident chat session. Sequences can reset after a restart or eviction, with no epoch/cursor-expired signal. Some lost events are not detectable from sequence gaps. Durable, lossless resume cannot be promised; reconcile before reusing a cursor after a known reset.
- Replay and subscription are not atomic. Waiting for `ping` before a new message reduces that race, but does not fix every existing-turn attach case.
- There is no device-claim/session-routing protocol. All subscribers receive a chat's events. Use one executor or a shared atomic call store.
- Approval resolution currently returns HTTP 409 and is unavailable as a completed workflow. A successful steer acknowledgement does not guarantee changed execution. Both low-level methods preserve the API response.
- Remote context persistence is best-effort. A restore acknowledgement does not establish durability.
- Signed artifact downloads require opaque `artifact` and `generation` identifiers, optional `expires`, and `signature`. Preserve these server-supplied values and do not log signed URLs. Legacy `path` parameters are unsupported.
- Capabilities are positive feature discovery, not an event-type allowlist. A valid unknown event remains accessible through its raw data.
- Completion responses contain pagination metadata; use the declared `Page` parameter and existing pagination helpers.

No automatic mutation retries occur. Optional GET retries apply only to JSON operations and retryable statuses, with exponential jitter and `Retry-After`. Stream/binary partial reads are never retried as ordinary GETs. Errors expose status, type, code, details, request ID and retry delay; their string representation and client/config formatting redact sensitive information. `Observer` receives only operation/status/attempt/duration.

## Development and verification

```sh
python3 -m pip install -r scripts/requirements.txt
python3 scripts/generate.py
gofmt -w models_generated.go operations_generated.go events_generated.go open_models_generated_test.go
go mod download
go test -race -coverprofile=coverage.out ./...
go vet ./...
python3 scripts/check_coverage.py coverage.out
```

CI runs `govulncheck` on the latest Go 1.27 patch release. Past measurement for this branch: a local run on Go 1.27.1 reported standard-library advisories, while a run scoped to that one job with `GOTOOLCHAIN=go1.27.4` passed. Use a patched toolchain for builds. Do not recommend or ship an unpatched Go runtime in production.

The generator creates models, named operations and event payloads; transport, replay and tool execution are handwritten. CI verifies generated outputs are reproducible and the pinned contract hashes are unchanged, then runs unit/integration mocks, the race detector, static checks and a coverage floor. The shared event, SSE, and signature fixtures test cross-language wire compatibility. Language-specific helpers and storage adapters differ; use this repository’s API reference for Go behavior.

## License

MIT, Copyright (c) 2026 DigItalyGo. The original repository license is preserved. Dependencies retain their own licenses.

### Source provenance

`contract/provenance.json` records the six byte-exact HTTP, current/legacy event, Wiki, terminal snapshot and native-task contracts separately from SDK-authored/generated fixtures. Source entries preserve the original commit, source path, byte count, SHA-256 and Git blob identity. Public guides in `docs/` are SDK documentation, not copied source contracts. `python scripts/check_contracts.py` verifies every retained entry; `python scripts/test_check_contracts.py` checks that snapshot drift is rejected. The contracts are bundled, so reading or building this SDK does not require access to another repository.

See [chat attachments](docs/chat-attachments.md) for upload, conversion, retry and streaming with files. This surface is unreleased until the matching backend is deployed.

See [native background tasks](docs/background-tasks.md) for opt-in task sessions, signed post-turn tools, final delegated-job outcomes, cancellation and phase classification. This surface is unreleased.

## Project resources, deletion and observability

The historical 150-operation baseline is pinned to Envai Teams commit `3d0ea93c37c311d37311a352781117978d7c27b7`. The current effective contract overlays certified protected context and explicit PII schemas from commit `1f1d2d0fa924d004cc5b439c5f8a3c6f782a1434`; the project-key surface contains 94 methods (91 callable plus 3 API-key stubs). The following fourteen earlier project methods remain covered by the historical baseline.

| Group | Methods | Count |
| --- | --- | --- |
| Workspace deletion | `DeleteWorkspace` | 1 |
| Chat update and deletion | `UpdateChat`, `DeleteChat` | 2 |
| Chat crons | `ListChatCrons`, `GetChatCron`, `UpdateChatCron`, `DeleteChatCron` | 4 |
| Project skills | `ListProjectSkills`, `CreateProjectSkill`, `GetProjectSkill`, `UpdateProjectSkill`, `DeleteProjectSkill` | 5 |
| Project reports | `GetProjectUsage`, `GetProjectLogs` | 2 |

Cron creation has no public endpoint and no SDK method; schedules are created only by the server's native cron tool during an active turn. The signatures, request fields and error behavior are in the [API reference](docs/api-reference.md#project-resources-deletion-and-observability).

Key behavior:

- **Deletion is a cut, not a purge.** `DeleteWorkspace` and `DeleteChat` return HTTP 200 with a `CleanupResult`. Its `Cleanup` intents are typically `pending` or `processing`: access is cut and content removal is still outstanding. A 200 does not mean content was physically purged. Accounting rows and completion metadata are retained. Cron cancellation and skill deletion return 204 with no body.
- **No automatic cancellation or retry.** A delete refused with HTTP 409 is returned as `*APIError`; the SDK just surfaces 409. Conflicts arise from active turns or active cron protection, and backend active cron protection can persist even after turn cancellation without guaranteeing that cancellation removes the guard. Inspect the error code and existing cron, occurrence, and turn state, taking explicit operator action where appropriate rather than treating destructive turn cancellation as a generic recipe.
- **No mutation retries.** Failures such as 402 (billing refusal) or 503 (for example the new `provider_configuration_error` on image generation) surface as `*APIError` with the server `Status`, `Type` and `Code` preserved. The SDK does not retry mutations.
- **Logs have three views.** The low-level `GetProjectLogs` returns the `json.RawMessage` body unchanged. Use `GetProjectLogsEvents` (paginated `ProjectLogCollection`), `GetProjectLogsAnalytics` and `GetProjectLogsFilterCatalog`, which set the matching `view` and unwrap the actual response shape.
- **Numeric page iterators.** `ProjectUsagePages` and `ProjectLogPages` are `iter.Seq2` helpers like `CompletionPages`. They use the numeric `page` filter and the local origin, honor context cancellation and `break`, and never follow an external `next` URL.
- **Skill request maps stay maps.** `ProjectSkillCreateRequest` and `ProjectSkillUpdateRequest` are `map[string]json.RawMessage`, not structs. Omit a key to leave it unchanged; pass `json.RawMessage("null")` only for `description`, which is nullable.

```go
skill, err := client.CreateProjectSkill(ctx, envai.CreateProjectSkillParams{
    ProjectID: projectID,
    Body: envai.ProjectSkillCreateRequest{
        "name":    json.RawMessage(`"incident_response"`),
        "content": json.RawMessage(`"# Incident response\n"`),
    },
})
if err != nil { return err }

for page, err := range client.ProjectUsagePages(ctx, envai.GetProjectUsageParams{
    ProjectID: projectID,
    From:      envai.Present("2026-11-01"),
    To:        envai.Present("2026-11-07"),
}) {
    if err != nil { return err }
    for _, day := range page.Data {
        _ = day.Totals // decimal strings per currency; never sum across currencies
    }
}
```

Prior project operations did not change ATP events. The PII contract adds three typed ATP events (42 total). `chat.cron.wakeup`, `chat.title.updated`, `billing.limit_reached` and `billing.credit_exhausted` were already typed. Billing events may have a null `turn_id` before admission or a real `turn_id` midturn, and are never turn terminals. Contract 2 (v2) remains frozen. This SDK exposes no human administration or financial surface, and the three API-key operations remain local stubs.

## Pagination, polling and shared tool persistence

`ListCompletionsParams.Page` selects an explicit page. `CompletionPages(ctx, params)`, `ProjectUsagePages(ctx, params)` and `ProjectLogPages(ctx, params)` iterate validated numeric pages on the configured API origin and stop when the consumer breaks. They never follow server-supplied links to another host.

`WaitForSource`, `WaitForWikiOperation` and `WaitForImage` perform read-only polling with positive `PollOptions{Interval, Timeout}`. `GenerateAndWait` admits an image once, then polls using the same overall deadline. Terminal failures/cancellations remain typed results; uncertain admissions are not resubmitted. Source polling never starts conversion retries or indexing. All helpers also honor caller context cancellation.

`PostgresCallStore{DB: db}` shares tool claims and observed barriers across workers. Apply `PostgresCallStoreSchema` as an explicit application migration before using it; constructors perform no DDL and never close your database. Set a stable, account/deployment-specific runner namespace. Atomic claims never reclaim existing work; locked versioned updates preserve observed resolved/ambiguous states against late submissions. Corrupt or conflicting ownership records fail closed. Application side effects still require transactions or call-ID idempotency; this is not an exactly-once execution guarantee.

For canonical HTTP request/response validation, set `Config.StrictValidation: true`.
This validates parameters and JSON/multipart request shapes before capability
preflight or mutation admission, and validates JSON success envelopes before
resource unwrapping. Missing required fields, invalid enums/types/ranges and
unsupported success statuses fail with `ProtocolError`. The default preserves
existing additive REST hydration; native task and event validation remain active
in either mode. Binary downloads and SSE retain their dedicated validators.
Schema compilation is cached; its first use is part of local validation work.

## Project tenancy and authentication

Workspaces, chats, agents and teams replace UserID ownership with ProjectID and nullable CreatedByUserID audit provenance. Completion adds ProjectID and APIKeyID, and UserID is now a nullable *string. Use project ownership checks, never the key creator. Workspace metadata is a json.RawMessage alias supporting objects and lists, including the server default [].

Tool registration is project-wide, not user-wide. Use ProjectTool methods and models. Deprecated UserTool aliases forward to project-scoped operations; they do not retain user-wide visibility. A project key selects its project, and any supplied project header must match it. Definition normalization ignores server-owned identity and audit metadata.

The byte-exact base server snapshot contains 150 operations; the separate protected-context PII overlay adds one project operation. The effective scoped SDK surface is 152 operations, with 95 project methods (92 callable plus 3 discoverable API-key administration stubs). API-key list/create/delete still fail locally on the project client with ErrAPIKeyManagementUnsupported; use HumanSessionClient with its own authenticated session and CSRF token instead. See [credential-scoped clients](docs/credential-scopes.md) for scoped construction and security boundaries.

Explicit historical legacy completion reads retain their frozen numeric/owner contract; current strict response validation still requires project ownership fields.

### Protected context and field-level PII

See [protected conversation context and tool field policy](docs/protected-context.md).

### Client-owned exact-model turns

`SendChatMessageWithModel` submits a `ChatMessageWithModelRequest` on the ATP v3 exact-model route. It requires `client_turn_context_v1` support, a nonempty idempotency key and a standalone agent explicitly configured with `client_turn_context_v1: true` and an empty system prompt. Pass `ClientTurnContext` with the complete prompt and exact `ClientTurnTool` declarations for this turn. `ClientTurnContextDigest` on the accepted response contains the admitted SHA-256 receipt; it is required on this route. Keep the existing `SendChatMessage` method for ordinary, attachment or protected messages. The SDK's separate client-turn projection is pinned to Envai Teams commit `4f3257af2b90e408c03dd8a2ed10cc58ea946975` and doesn't repin unrelated APIs.
