# Credential-scoped clients

The pinned server contract is unchanged: `3d0ea93c37c311d37311a352781117978d7c27b7`, ATP 3, 150 distinct operations.
`OperationInventory()` describes every operation and its exact canonical method/path and scopes.
Each client's `OperationIDs()` describes its own named methods, not all server methods.

| Client | Methods | Credential boundary |
|---|---:|---|
| Existing `New(Config{...})` project client | 93 (90 callable) | Existing project API key or explicitly uncredentialed legacy methods |
| `NewHumanSessionClient(Config)` | 100 (98 callable) | Private cookie jar and explicit CSRF receipt; no project key |
| `NewPublicCallbackClient(Config)` | 9 | No cookies, bearer or CSRF; signature passed only to its declared endpoint |
| `NewInternalServiceClient(ServiceConfig, token)` | 2 | Distinct internal service bearer (project-shaped credentials rejected) |
| `NewBillingServiceClient(ServiceConfig, secret)` | 4 | HMAC-SHA256 signed billing service requests |

The 49 dual-auth operations overlap the project and human surfaces. The pinned schema labels two paid image mutations dual-auth; the deployed paid-boundary middleware requires a project key. Human `CreateImageGeneration` and `UploadImage` refuse locally before HTTP. The existing three project API-key administration stubs remain unchanged and callable on the human client.

Human workflow: call `GetAuthCsrf`, then `Login` with typed request. Call `GetAuthCsrf` again after login, registration, password reset or logout before another mutation. CSRF is invalidated before a session-changing request even on uncertain outcomes. Never retry a mutation automatically. Signed email verification uses its typed path and query.

Public callbacks: pass exact original signed JSON bytes to Stripe and provider callback methods (the provider method uses `HandleProviderWebhookRawParams`), and original octet-stream bytes to ElevenLabs. The signature is passed in the corresponding declared header. This SDK does not verify a provider webhook on the receiver's behalf.

Internal and billing constructors accept explicit `ServiceConfig.AllowTrustedPrivateHTTP` only for private fixed-origin service addresses, if the deployment uses trusted private transport. Prefer HTTPS. Human/public HTTP is permitted only with explicit loopback test configuration. Scoped clients disable ambient proxies, redirects, automatic application retries and cross-origin JWKS configuration. Public/internal/billing do not reuse an ambient cookie jar. A credential is never substituted for another scope.

Billing uses root `/internal/v1/billing/...` paths, never the public API prefix. It signs exact serialized request bytes once, a fresh cryptographically random nonce, UTC Unix timestamp, fixed `envai-billing` audience, uppercase method and escaped raw path. Signature headers are signer-owned; query strings are prohibited. No automatic replay, even on ambiguous outcome. Use a distinct service secret of at least 32 ASCII bytes.

All scoped clients validate requests and successful responses against the pinned canonical contract. Tests use synthetic loopback fixtures, never live service or financial mutations.
