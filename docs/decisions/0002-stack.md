# ADR-0002: Go + PostgreSQL only, one service, one Docker server
- Status: accepted
- Date: 2026-12-29
- Related: docs/PRODUCT.md (Technical boundaries)

## Context
The legacy project ran ~30 containers: Temporal, two Redis servers, ClickHouse, ClamAV, LiveKit, Keycloak and more. Its lessons (`docs/LEGACY_REFERENCE.md`, "Do differently") point to three problems: the infrastructure cost more than it gave, Redis held durable state in an evictable cache, and ClickHouse was added early while nothing read from it. The owner knows Go. The first users are an internal team, served from one server.

## Decision
- Backend in **Go**, as **one service** (gateway + admin API + login).
- **PostgreSQL** is the only data store. No Redis, no message queue, no separate auth service in v1. Rate limits and caches live in process memory or in Postgres.
- The request log is written and read through **one storage interface**. A ClickHouse implementation can be added later without changing callers.
- Deployment target: **one server with Docker Compose**.
- Migrations run automatically at startup with a migration tool. No hand-applied SQL.

## When to revisit
- **ClickHouse:** only with a new ADR that shows a measurement, for example usage queries slower than an agreed limit at real data volume.
- **Redis:** only if we run more than one gateway instance and need shared rate-limit state.

## Alternatives considered
- ClickHouse from day one: rejected. Second datastore to run and back up before any proven need (legacy lesson).
- Python / TypeScript: rejected. The owner prefers Go.

## Consequences
- Simple to run, back up and debug. Fewer moving parts to keep in sync.
- With one instance, in-memory rate limits reset on restart. This is acceptable for an internal team.
- Admin UI technology is still open (PRODUCT.md open question 3) and gets its own ADR.
