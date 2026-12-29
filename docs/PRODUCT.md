# Product scope — theM-slim

> Owner decisions recorded 2026-12-29 (session with Claude). Approved by merging the PR that adds this file.
> Sources for background: `docs/LEGACY_REFERENCE.md`. **UNKNOWN** = not verified. **[DECIDE]** = still open.

## One sentence
A self-hosted **AI gateway for one organization**: the company's apps and scripts call theM-slim instead of calling AI providers or tool (MCP) servers directly, and theM-slim decides who may call what, protects personal data, enforces budgets, and records every call with its tokens and cost.

## The one problem it solves
AI usage inside the company is uncontrolled: provider keys are copied into many scripts, nobody can say who spends what, personal data can reach external models, and a runaway loop or a leaked key costs money with no limit. theM-slim puts one controlled point in front of the providers and tools.

## First users
An **internal team** in the company. One install serves one organization.
- **Admin:** connects providers and tool servers, creates clients, sets rules, reads usage.
- **Viewer:** reads usage and the request log.
- **Client:** an app or script (not a person) that calls the gateway with its own token.

## In scope (v1)
Built as separate features, **one at a time, in this order**. Each feature gets its own spec in `specs/NNN-name/`.

| # | Feature | What "done" looks like |
|---|---|---|
| 1 | **Core gateway** | OpenAI-compatible `chat/completions` (sync + streaming), providers **OpenAI-compatible + Anthropic** (keys encrypted, never leave the server), clients with their own tokens (shown once, stored hashed, revocable), local admin login, mock provider, one-command install on one Docker server with automatic migrations |
| 2 | **Policies and cost** | Per client, with an org default: allowed models, max tokens, monthly USD budget, requests-per-minute. Admin-editable price table. Rejected calls are still logged |
| 3 | **Request log and usage** | One row per call (client, model, status, tokens, cost, latency, error); usage by client / model / day; spend vs budget |
| 4 | **PII protection** | Scan prompts for personal data (cards, emails, phones, IDs). Per-policy mode: off / flag / mask / block |
| 5 | **SSO** | Sign-in with any standard OIDC identity provider (Microsoft Entra, Okta, Google, Keycloak…), with group → role mapping (admin / viewer). The local admin stays as a backup login. Tested end to end against a test Keycloak that plays "the company" (`docs/decisions/0003-sso-oidc-test-idp.md`) |
| 6 | **End-customer usage** | An app can pass its own end-user ID; usage and limits per end-user |
| 7 | **Request/response capture** | **Off by default.** Admin can turn it on per client, with a retention period, and stored text is masked by the PII feature first |
| 8 | **MCP tool gateway** | Tool calls go through theM-slim: register MCP servers, health checks, per-client allow-list of tools, audit log of every tool call, limits. The largest feature, so it comes last |

## Technical boundaries (see `docs/decisions/0002-stack.md`)
- Go backend, PostgreSQL only. No Redis, no message queue, no separate auth service in v1.
- Request log written through one storage interface, so **ClickHouse can be added later** if measurements show Postgres is too slow. Adding it needs a new ADR with the measurement.
- Runs on **one server with Docker Compose**.

## Non-goals (explicitly NOT in v1)
- Visual workflow builder / App Canvas, flows, Debug Mode.
- Durable orchestration: Temporal, workers, runs, human-approval steps.
- Agents: A2A server/client, agent builder, agent runtime.
- Voice / WebRTC / LiveKit.
- ClickHouse, events pipeline, Redis Streams (until an ADR, see above).
- File security: ClamAV, MinIO, quarantine.
- **Multi-tenant.** One organization per install. No tenants, no tenant slug in URLs, no RLS layer.
- An upgrade path to legacy theM. This is a separate product.
- Bundled identity provider (Keycloak). Testing SSO may use one, but it is not shipped.
- Gateway tool/function calling passthrough, embeddings, cost-aware routing, policy-as-code engine.
- MCP security scanning; theM-slim acting as an MCP server for outside clients.
- Kubernetes / Helm, BYOC or air-gapped packaging.
- Marketing site, demo agents.

## Definition of Done for v1
On a clean machine, one command passes:
`docker compose up -d && ./scripts/smoke.sh`
covering every feature above end to end, with the mock provider and a fake MCP server.
Plus: CI green on `main`, every REQ-ID has at least one test, `docs/` matches the code, and the running version is visible (build SHA on the health endpoint).

## Operations (decided 2026-12-29)
- **Monitoring (basic):** health endpoint (with build SHA), metrics endpoint, structured JSON logs, and an external uptime check that alerts when the server does not answer. Part of feature 1.
- **SSO:** generic OIDC, no provider-specific code. The company's real provider is UNKNOWN; it is connected by configuration when feature 5 is done.

- **Admin UI:** React, built into the Go binary, one container (`docs/decisions/0004-admin-ui.md`).
- **Budgets (default, can be extended later):** monthly USD budget per client. A client that reaches it is blocked until the next month. Daily or token limits are not in v1.

## Open questions
- None. Next: spec for feature 1.
