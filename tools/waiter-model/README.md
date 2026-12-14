# Waiter lifecycle model

Use the version 1.3.0 checker and model. [Shared provenance and model assumptions](README.v3.md) describe the server pin, state transitions, witnesses and limits. [Distribution digests](SHA256SUMS.v3) cover the checker, model, report and provenance. `TestWaiterModelDistributionDigests` also pins the manifest and preserves the earlier pair as an archive.

## Reproduce from the Go module root

```bash
(cd tools/waiter-model && sha256sum -c SHA256SUMS.v3)
python3 tools/waiter-model/waiter_model_check_v3.py --model tools/waiter-model/waiter-model.v3.json --check --negative
go test -count=1 .
```

The Python standard library checker explores 992 states and 1,048 edges to depth 10. All 24 witnesses replay and all 18 mutants produce exactly their expected violations. The [canonical report](checker-report.v3.json) records the details. Exploration stops with an error on truncation. Bounds are 60,000 states, depth 16 and three reads. These finite safety checks do not prove transport behavior or liveness.

## Go conformance

`Client.WaitIndependentJob` and `Client.ResumeDelegatedJob` call `PollOptions.bounded` in `waiters.go` before capability negotiation. In `job_waiters.go`, `jobWaitStop` checks cancellation and the absolute deadline, including equality. `negotiateJobWait` checks before and after `requireFeatures`. `readTaskSnapshot` checks before the task GET, after the HTTP call and after reading the body. Both waiters check again before accepting a terminal snapshot.

The checker separates dispatch from delivery. In `client.go`, each waiter HTTP attempt checks the original wait budget and request context before dispatch, then checks the wait budget after the HTTP call. GET retries wait on the request context and repeat the dispatch checks.

| Properties | Production behavior and executable tests |
| --- | --- |
| P1, P2, P6, P8, both modes' `whole_wait`, `live_start`, `stop_wins` and `timely_terminal` | On Go 1.25 and later, `TestJobWaiterOriginalBudget` in `job_waiters_test.go` checks live dispatch, one deadline across capability and task GETs, exact request sequences and timely completion. It checks that cancellation or expiry takes precedence over late success, capability denial and `task_unknown`. `TestTerminalSnapshotAfterDeadlineStaysTimeout` covers late terminal responses in both modes. |
| Both modes' `live_start` and `stop_wins` | On Go 1.25 and later, `TestJobWaiterStopsBetweenReads` in `job_waiters_clock_test.go` uses `testing/synctest` to check cancellation and expiry at entry, during the polling interval and during capability or task retry delays. It checks elapsed time, an empty result and no further dispatch. |
| P3, P4, P5, P7, P9, P10 | `TestSharedSDKParityCorpus` in `sdk_parity_test.go` exercises the capability, status, identity, unknown task and target cases listed in the shared mapping. `TestIndependentWaiterRejectsInvalidSnapshots` checks independent task, target and explicit empty origin. `TestDelegatedResumeIdentityRules/task_mismatch` checks that a completed snapshot with the wrong task ID yields a `ProtocolError` and an empty result after one task GET, without mutations. |
| `D.origin_required`, `D.origin_comparison` | `TestDelegatedResumeIdentityRules` in `job_waiters_test.go` checks nonempty origin even without the request, exact comparison with a retained request and receipt authority over omitted or conflicting targets. |
| `independent.stop_wins` | `TestSharedSDKParityCorpus/independent.timeout.terminal_after_deadline` serves running, records a second GET before the original deadline and attempts the scripted completed response after expiry. `assertLateTerminal` joins the loopback handler and checks the empty result and exact operations. The transport may interrupt delivery, so the local adapter tests separately exercise the waiter guard. |

The frozen 53-case revision 3 corpus is unchanged. The focused Go tests supplement it without adding case IDs.
