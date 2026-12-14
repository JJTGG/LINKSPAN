# LINKSPAN

**Universal integration and orchestration infrastructure by TGG HUB.**

LINKSPAN connects external platforms and services, exposes provider capabilities through consistent contracts, and enables developers, applications, AI agents, and people to invoke operations and coordinate cross-platform workflows.

## Project status

LINKSPAN is in its initial implementation-bootstrap phase. Product direction and the provisional architecture are documented in the private TGG HUB GitBook space. Open implementation decisions must not be silently treated as approved.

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

## Local development

Requirements: Go 1.27 or newer, Docker Engine, and the Docker Compose plugin.

Create and configure the local environment file, then start PostgreSQL and the API:

```sh
cp .env.example .env
# Edit .env and replace the local development password in both PostgreSQL and DATABASE_URL settings.
make db-up
make db-status
make test
make run
```

The API requires `LINKSPAN_DATABASE_URL` and verifies PostgreSQL connectivity before it starts. The default local URL in `.env.example` is loopback-only and disables TLS for local development; use appropriate TLS and credential management in deployed environments.

PostgreSQL is exposed only on the loopback interface by default. The named Docker volume persists data across container restarts. To stop the database without deleting its data, run `make db-down`.

The credentials in `.env.example` are for local development only. Never reuse them in production.

- `GET /healthz`: process liveness; does not depend on PostgreSQL.
- `GET /readyz`: readiness; returns success only when PostgreSQL responds to a ping.

CI runs unit tests and a PostgreSQL-backed connection/query test against PostgreSQL 18.

## Documentation

Detailed product, architecture, security, delivery, and decision specifications are maintained in the private TGG HUB GitBook space.

## Stability

This project is pre-release. APIs, schemas, connector contracts, and deployment configuration are not stable. Do not use it for production workloads.
