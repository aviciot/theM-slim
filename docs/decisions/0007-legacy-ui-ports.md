# ADR-0007: Legacy Slim UI pieces ported into the new admin UI
- Status: proposed
- Date: 2026-12-30
- Related: REQ-046, REQ-050–055; ADR-0004; specs/001-core-gateway/plan.md §11; tasks T010, T021, T028, T037

## Context
ADR-0004 keeps the look of the legacy Slim screens and allows selective porting. CLAUDE.md requires each reused piece to be justified, simplified, tested and recorded in `docs/decisions/`. This ADR is that record for feature 1. The legacy files are in `../theM-legacy/frontend/src/` (Next.js 16, React 19, Tailwind 4, mostly inline styles). Nothing is copied as a file: structure and look are re-typed into the Vite app.

## Decision
Exactly these pieces are ported (the PORT rows of plan §11):

| Legacy piece (lines) | Ported as | Why | Changed | Test (task) |
|---|---|---|---|---|
| `app/globals.css` (331, tokens only) | `web/src/styles/theme.css` (Tailwind v4 `@theme`) | the `--tm-*` light/dark tokens carry the look | tokens only; no canvas tokens, no icon `@font-face`, no `!important` hacks | T010 |
| `public/logos/theM-clean.svg`, `public/favicon.svg` | `web/public/` | the owner's brand | none | T010 |
| `app/login/page.tsx` (310) | `web/src/pages/login/` | the owner likes the login look | no tenant lookup / SSO / org code / edition / zustand / `next/navigation`; **no dev prefill `admin`/`admin123`**; inline `<style>` → CSS (CSP); new product text; ≤ 130 lines | T021 |
| `components/Sidebar.tsx` (277, Slim branch) | `web/src/components/Sidebar.tsx` | the Slim layout | feature-1 items only (Providers, Models, Clients, Account); `NavLink`; CSS hover; inline SVG icons; no tenant logo / edition / zustand; ≤ 120 lines | T021 |
| `app/admin/gateway/GatewayShell.tsx` (21) | `web/src/components/PageFrame.tsx` | title/subtitle frame | router layout instead of AuthGuard + Sidebar | T021 |
| `app/admin/settings/Toggle.tsx` (28) | `web/src/components/Toggle.tsx` | small and good | Tailwind; `role="switch"` + `aria-checked` | T021 |
| `app/admin/gateway/ClientsTab.tsx` (211) | `web/src/pages/clients/` | create row + table + one-time token flow | no app/policy/usage columns; revoke instead of delete; rename; token prefix; Tailwind; generated client | T028 |
| `app/admin/gateway/ConnectInfoPanel.tsx` (118) + `ClientConnectCard.tsx` (33) | `web/src/components/ConnectPanel.tsx` (merged) | snippet tabs + copy match REQ-053/054 | no tenant slug; `${public_url}/v1`; curl + Python `openai` SDK + JS `openai` SDK; model from enabled models; clipboard fallback; design-token colours; `token?` prop | T028 |

**Rewritten, not ported:** provider panels `LLMProvidersPanel.tsx` / `LLMProviderKeysPanel.tsx` (different data model; T024, T025), `AuthGuard.tsx` (T021), `layout.tsx` (its inline theme script breaks CSP; T010), `gatewayShared.tsx` (hard-coded colours; T028).
**Dropped:** `lib/api.ts`, `lib/apiTypes.ts`, `lib/apiClient.ts` (replaced by generated types), the 964 KB `material-symbols-outlined.ttf` icon font (inline SVG instead), `AISetupNav.tsx`, `EditionGate.tsx`, `admin/gateway/page.tsx`, `admin/settings/page.tsx`.
**Later features:** policy components (feature 2), requests/usage and client detail (features 3, 6), Control Tower (feature 3).

Each ported screen is then refined with the frontend-design skill. Each port has a Vitest test in its task, and T037 runs a Playwright test of the built app under the real CSP (no violations, no console errors). The implementing task updates the "Changed" column with what was actually done.

## Alternatives considered
- Port the whole legacy Slim frontend: rejected (Next.js, BFF, hand-written types, ~39k lines).
- Design every screen from zero: loses the look the owner approved.

## Consequences
- A small, known starting point for each screen; every port is tested.
- No legacy dev credentials, inline scripts/styles or icon font reach the new app.
- Later features that port more legacy UI (for example Control Tower in feature 3) add rows here or write a new ADR.
