# Opt-in PII protection (ATP v3)

Protection is per turn. Set `ChatMessageRequest.Anonymize = envai.Present(true)`
or `TurnOptions.Anonymize = true`. An optional `PIIDictionary` seed is a
placeholder-to-original map; a nonempty seed requires protection. Native
attachments are not supported on protected turns. The client checks the
`pii_anonymization` capability before sending and requires a 202 acknowledgment
with `anonymize: true`. It never retries or downgrades the mutation when
acceptance is uncertain. Upgrade and drain all unsupported gateway instances
before using personal data: an older gateway may accept an ordinary turn.

`Event.TypedPayload()` exposes anonymization start/finish and dictionary delta
events, as well as privacy fields on terminal events.
`RecoverChatDictionary(ctx, params)` returns a chat-wide snapshot if `TurnID`
is omitted or a delta if `TurnID` is set. Both data variants are checked
against the requested identities. Dictionary values are sensitive and are
not display text; only use them within the application scope that authorized
retrieval. Never allow them into logs, telemetry or shared state.

When `RunTurn` opts into protection and runs client tools, it verifies the
foreground proof against the bound chat and turn before effects. For a manually
managed foreground stream, `ToolRunner.HandleScoped` performs that check
without falling back to the legacy signature. Unprotected and detached tool
flows use their existing proof. Application authorization and safe handling
of externally disclosed data remain the caller's responsibility.

This SDK source targets the contract in Teams PR #50 at
`6b5c4f776d67b10b819a60c6295c6b5889017afb`; it does not assert availability on
a deployed server.
