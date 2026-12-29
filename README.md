# LINKSPAN

**Universal integration and orchestration infrastructure by TGG HUB.**

LINKSPAN connects external platforms and services, exposes provider capabilities through consistent contracts, and enables developers, applications, AI agents, and people to invoke operations and coordinate cross-platform workflows.

## Project status

LINKSPAN is in its initial implementation-bootstrap phase. Product direction and the provisional architecture are documented in the private TGG HUB GitBook space. Open implementation decisions must not be silently treated as approved.

## Implementation and evidence

The current repository is a Go/PostgreSQL foundation, not yet a general-purpose integration service.

| Implemented foundation | Current boundary |
| --- | --- |
| API process, liveness and readiness | No general connector execution API claimed |
| Principal, workspace and membership persistence | No complete account or workspace management surface claimed |
| Scoped capability grants and revocation history | Calling-service grant administration policy remains required |
| Versioned schema migrations and integration tests | No production migration or deployment certification |

[CI run for main at 45baec8](https://github.com/JJTGG/LINKSPAN/actions/runs/49303197830) passed Compose validation, formatting, vet, SQL migration validation/application and Go tests in a disposable PostgreSQL environment.

```mermaid
flowchart LR
    A[API process] --> H[Health and readiness]
    A --> P[PostgreSQL pool]
    P --> D[(LINKSPAN schema)]
    T[Tenancy repository] --> D
    G[Authorization repository] --> D
    M[Goose migrations] --> D
```

The diagram shows the current foundation and persistence boundaries. Provider connectors, workflow orchestration, MCP, SDKs and dashboard are architectural direction, not available services.

## Architectural direction

- Capability-first and protocol-independent integration model.
- Provider-aware connectors with centrally enforced authorization.
- Direct synchronous operations and durable asynchronous workflows.
- Self-hostable-first deployment; managed hosting is optional.
- Modular monolith with independently runnable workloads.
- Go backend, PostgreSQL application database, and Temporal for durable workflow orchestration (provisional baseline).
- REST, MCP, SDKs, event interfaces, web dashboard, and native mobile applications.

## Repository layout

- `cmd/linkspan`: API application entry point.
- `internal/config`: process configuration.
- `internal/database`: PostgreSQL connection pool.
- `internal/httpserver`: HTTP transport, liveness, and readiness endpoints.
- `internal/authorization`: scoped capability-grant persistence and authorization checks.
- `internal/tenancy`: principal, workspace, membership, and lifecycle persistence operations.
- `migrations/postgres`: versioned PostgreSQL schema migrations managed by Goose.

## Local development

Requirements: Go 1.27 or newer, Docker Engine, and the Docker Compose plugin.

Create and configure the local environment file, then start PostgreSQL and the API:

```sh
cp .env.example .env
# Edit .env and replace the local development password in both PostgreSQL and DATABASE_URL settings.
make db-up
make db-status
make migrate-validate
make migrate-up
make migrate-status
make test
make run
```

Goose is pinned to `v3.30.2` in the Makefile and is invoked through `go run`; it does not become an application runtime dependency. The SQL migrations are versioned and kept in the repository. CI validates the migration files and applies them to its disposable PostgreSQL database.

Migrations are an explicit deployment operation. The API does not attempt to mutate the database schema during startup, avoiding migration races between replicas. Run migrations once as a deployment step before starting or upgrading application instances. `make migrate-down` reverses one migration and should be used only in controlled development or recovery procedures after reviewing the migration and its data impact. Do not treat schema rollback as a substitute for backups.

The first schema migrations establish the LINKSPAN-owned PostgreSQL namespace, typed principals, workspaces, and workspace memberships. A workspace owner must also be a member; the database enforces this relationship at transaction commit. Membership alone is not authorization. Capability grants are explicit, scoped to a resource type and optionally a resource identifier, and revocation is retained as a record. Grantor and revoker identities remain linked to principals independently of current workspace membership, so removing a member does not erase or block access to grant history. Authorization denies by default and requires an active principal, active workspace, current membership, and a matching unrevoked capability grant. Grant persistence does not decide who may administer grants; that policy must be enforced by a calling service. Repository status setters persist lifecycle state but do not define permitted state transitions.

The API requires `LINKSPAN_DATABASE_URL` and verifies PostgreSQL connectivity before it starts. The default local URL in `.env.example` is loopback-only and disables TLS for local development; use appropriate TLS and credential management in deployed environments.

PostgreSQL is exposed only on the loopback interface by default. The named Docker volume persists data across container restarts. To stop the database without deleting its data, run `make db-down`.

The credentials in `.env.example` are for local development only. Never reuse them in production.

- `GET /healthz`: process liveness; does not depend on PostgreSQL.
- `GET /readyz`: readiness; returns success only when PostgreSQL responds to a ping.

CI runs unit tests and PostgreSQL-backed integration tests against PostgreSQL 18.

## Documentation

Detailed product, architecture, security, delivery, and decision specifications are maintained in the private TGG HUB GitBook space.

## Stability

This project is pre-release. APIs, schemas, connector contracts, and deployment configuration are not stable. Do not use it for production workloads.
