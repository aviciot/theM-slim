# ADR-0003: Generic OIDC for SSO, tested against a dev-only Keycloak
- Status: accepted
- Date: 2026-12-29
- Related: docs/PRODUCT.md feature 5 (SSO)

## Context
The first users are an internal team. Which identity provider the company uses is UNKNOWN, and the owner wants broad support. Legacy theM used a Keycloak container as a fake customer login system to test SSO without a real customer (`../theM-legacy/keycloak/README.md`). That worked well. However, the legacy realm files contain dev default credentials, and its OIDC code was hand-rolled with validation gaps (`LEGACY_REFERENCE.md`).

## Decision
- SSO is **standard OIDC only** (authorization code flow with PKCE). There is no provider-specific code. Any OIDC provider works by configuration: issuer URL, client ID, client secret, groups claim.
- Use a **vetted Go OIDC library**, not a hand-rolled JWT/OIDC stack. The library is chosen in the feature 5 plan and recorded there. It must validate `iss`, `aud`, `exp` and `nonce`.
- A **test identity provider** (official Keycloak image) runs in development and CI only, behind a separate compose profile (`dev-idp`). It is **never part of the production install**.
- Its realm configuration is **written new** for this repo, not copied from legacy. It holds one fake company with test users in admin and viewer groups. Test passwords are generated at setup and are never committed.
- The SSO end-to-end smoke test logs in through this Keycloak in a real browser.

## Alternatives considered
- Provider-specific integrations (Entra, Okta SDKs): rejected. More code, and OIDC already covers them.
- Testing only against the company's real provider: rejected. CI cannot use it, and it slows down development.
- SAML / LDAP: not in v1. If needed later, Keycloak can bridge them in front of OIDC (new ADR).

## Consequences
- One code path covers all OIDC providers.
- The dev environment has one extra container, only when the `dev-idp` profile is on.
