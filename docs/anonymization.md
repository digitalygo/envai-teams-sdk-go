# Opt-in PII protection (ATP v3)

Protection is per turn. Set `ChatMessageRequest.Anonymize = envai.Present(true)`
or `TurnOptions.Anonymize = true`. An optional `PIIDictionary` seed is a
placeholder-to-original map; a nonempty seed requires protection. A seed without
`anonymize: true` is refused locally with `*envai.LocalUnsupportedError`: nothing
is sent, not even a capability preflight, so a dictionary value never reaches the
wire when the caller did not affirm protection. A protected turn that carries
attachments requires an explicitly advertised protected attachment resolver
(`chat_attachment_protected_text`, `chat_attachment_ocr_pii` or
`chat_attachment_direct_text_pii`); without one the turn is refused locally and
is never downgraded to a plain request. The client checks the
`pii_anonymization` capability before sending and requires a 202 acknowledgment
with `anonymize: true`. It never retries or downgrades the mutation when
acceptance is uncertain. Upgrade and drain all unsupported gateway instances
before using personal data: an older gateway may accept an ordinary turn.

`Event.TypedPayload()` exposes anonymization start/finish and dictionary delta
events, as well as privacy fields on terminal events.
`RecoverChatDictionary(ctx, params)` returns a chat-wide snapshot if `TurnID`
is omitted or a delta if `TurnID` is set. Both data variants are checked
against the requested identities. A failed dictionary read is classified from
the HTTP status alone: the returned error type, code, message and details never
reach the caller, and a 404 is never decoded as an empty dictionary.
Dictionary values are sensitive and are
not display text; only use them within the application scope that authorized
retrieval. Never allow them into logs, telemetry or shared state.

When `RunTurn` opts into protection and runs client tools, it verifies the
foreground proof against the bound chat and turn before effects. For a manually
managed foreground stream, `ToolRunner.HandleScoped` performs that check
without falling back to the legacy signature. Unprotected and detached tool
flows use their existing proof. Application authorization and safe handling
of externally disclosed data remain the caller's responsibility.

This SDK source targets the contract in Teams PR #50 at
`942e61b745914617d2c146ace2a4b311850729f7`; it does not assert availability on
a deployed server.
