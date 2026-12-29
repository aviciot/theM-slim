# ADR-0001: Restart in a new repo with slim scope
- Status: accepted

## Context
The original project grew very large and lost direction. We want a clean start that can be paused and resumed safely.

## Decision
New repository. Legacy repo is read-only reference. Scope is defined in docs/PRODUCT.md with explicit non-goals. State lives in files in the repo (STATE.md, specs/*/tasks.md), not in chat sessions.

## Consequences
Legacy code is reused only after justification, simplification, tests, and an ADR entry.
