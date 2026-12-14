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

- `cmd/linkspan`: application entry point.
- `internal/config`: process configuration.
- `internal/httpserver`: HTTP transport and health endpoints.
- `docs/architecture`: architecture decision records.

## Local development

Requirements: Go 1.27 or newer, Docker Engine, and the Docker Compose plugin.

Start the Go service:

```sh
make test
make run
```

The initial service listens on `:8080` by default. Configure it with `LINKSPAN_HTTP_ADDR`.

### PostgreSQL

Create a local environment file and start PostgreSQL:

```sh
cp .env.example .env
# Edit .env and replace the local development password.
make db-up
make db-status
```

PostgreSQL is exposed only on the loopback interface by default. The named Docker volume persists data across container restarts. To stop the database without deleting its data, run `make db-down`.

The credentials in `.env.example` are for local development only. Do not use them in production. The application does not yet connect to PostgreSQL; database configuration, migrations, and integration tests are subsequent implementation steps.

- Liveness: `GET /healthz`

## Documentation

Detailed product, architecture, security, delivery, and decision specifications are maintained in the private TGG HUB GitBook space.

## Stability

This project is pre-release. APIs, schemas, connector contracts, and deployment configuration are not stable. Do not use it for production workloads.
