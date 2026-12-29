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

## Design: keep the legacy Slim look, improve it (owner decision, 2026-12-29)
- The UI keeps the **screens, structure and look** of the legacy Slim edition, which the owner considers good overall. Legacy screens in `../theM-legacy/frontend/src/app/`:
  - `control-tower/` (tiles, trend chart, top lists, recent issues)
  - `admin/gateway/` (clients, policies, requests, connect panel)
  - provider setup
  - login
- Legacy components are React + Tailwind and **may be ported** selectively, following the CLAUDE.md legacy rule: each one is justified, simplified, tested, and listed in the feature's plan with what was copied and what changed. Next.js-specific code (routing, `next/*` imports, the BFF/proxy layer, the hand-maintained `apiTypes.ts`) is not ported; it is rewritten for Vite and the generated API types.
- When a screen is built, the design is improved with the **frontend-design skill**. Known weak spots to fix: the gateway pages' old dark, hard-coded styling, and their "closed-agent clients" wording (`docs/plans/slim-ui-design.md` §9 in legacy).
- Pages are added only when their feature needs them (feature 1: login, providers, models, clients, connect).

## Alternatives considered
- Go server-rendered pages with htmx: smallest option, but weaker for an interactive dashboard.
- Separate Next.js container: rejected. Extra container and proxy layer, the legacy pain points.

## Consequences
- One image and one deploy unit. The UI and API versions can never drift apart.
- Node.js is needed at build time only, not at runtime.
