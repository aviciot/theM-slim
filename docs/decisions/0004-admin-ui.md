# ADR-0004: Admin UI in React, built into the Go binary
- Status: accepted
- Date: 2026-12-29
- Related: docs/PRODUCT.md, ADR-0002

## Context
The admin UI needs a dashboard with charts, forms (clients, policies, providers) and an SSO login. The legacy frontend was a separate Next.js container: ~39k lines, a 1,348-line hand-maintained types file mirroring the Go API, a BFF proxy layer, no frontend tests in CI, and dev mode hiding TypeScript errors that broke production builds (`LEGACY_REFERENCE.md`).

## Decision
- A **React + TypeScript single-page app**, built with Vite, and **embedded into the Go binary** (`embed`). One container serves the API and the UI.
- The UI calls the Go API directly (same origin). No BFF or proxy layer.
- API types for the UI are **generated** from the API description (OpenAPI), never hand-maintained.
- CI runs the production build, type check, lint and UI tests on every PR.
- Chart and UI libraries are chosen in the first feature that needs them, and are kept small.

## Alternatives considered
- Go server-rendered pages with htmx: smallest option, but weaker for an interactive dashboard.
- Separate Next.js container: rejected. Extra container and proxy layer, the legacy pain points.

## Consequences
- One image and one deploy unit. The UI and API versions can never drift apart.
- Node.js is needed at build time only, not at runtime.
