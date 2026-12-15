# APE Control Plane

Multi-tenant control plane for Wi-Fi access points, built on top of an unmodified
[TIP OpenWiFi](https://telecominfraproject.com/openwifi/) core (`owgw`, `owfms`, `owsec`).

It owns what OpenWiFi does not: tenants and their site tree, AP inventory with
business fields, user accounts with role-based access, and configuration profiles
that are inherited down the tree and rendered into the uCentral configuration
pushed to each AP.

| Process | Binary | Responsibility |
| :--- | :--- | :--- |
| API | `cmd/api` | REST API for the admin UI and integrations |
| Worker | `cmd/worker` | Kafka consumer: delivers rendered configs to APs, caches AP telemetry |

## Documentation

| Read this | When |
| :--- | :--- |
| [docs/architecture.md](docs/architecture.md) | Before writing code: layers, dependency rules, request flow |
| [docs/adding-a-feature.md](docs/adding-a-feature.md) | Adding a new model or API endpoint (step-by-step checklist) |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Coding conventions, tests, pull requests |
| [api/openapi/openapi.yaml](api/openapi/openapi.yaml) | API contract (also served at `/scalar` and `/openapi.yaml`) |
| [docs/adr/](docs/adr/) | Why the main technical decisions were made |

## Quick start

Requirements: Go 1.26+. Docker is optional (only for the full local stack).

```bash
# Start PostgreSQL, then run the API (DATABASE_URL is required)
docker compose up -d postgres
export DATABASE_URL="postgres://ape:ape@localhost:5432/ape_control_plane?sslmode=disable"
go run ./cmd/api
# -> http://localhost:8080/scalar

# Run every test (set TEST_DATABASE_URL to include the end-to-end test)
go test ./...

# Full local stack: PostgreSQL, Redis, Redpanda, API, worker
docker compose up --build
```

Configuration is read from environment variables; see [.env.example](.env.example).
Every process stops with an error if `DATABASE_URL` is missing.
With `APP_ENV=production` the process refuses to start without a
non-default `JWT_SECRET` of at least 32 characters.

Routes under `/api/v1` require `Authorization: Bearer <token>`, an HS256 JWT signed
with `JWT_SECRET`. There is no login endpoint yet.

The token carries the user's roles. Check permissions in the use case with
`principal.Require(...)` and `principal.RequireTenant(...)`; see
`internal/domain/identity/role.go` for the roles.

`user` is the one example domain: an empty skeleton in every layer. Fill it in,
or copy its layout for a new domain.

## Project structure

```
ape-control-plane/
├── cmd/                       Process entry points (main packages only)
│   ├── api/                     HTTP API
│   └── worker/                  Kafka consumer
├── internal/
│   ├── domain/                ① Business model and rules. Pure Go, no I/O.
│   │   ├── identity/            user
│   │   └── apperror/            the single error model (codes)
│   ├── application/           ② Use cases: authorization + orchestration
│   │   ├── port/                interfaces for everything external
│   │   └── user/
│   ├── infrastructure/        ③ Adapters implementing the ports
│   │   ├── persistence/postgres/  pgx repositories + migrator
│   │   ├── cache/redis/
│   │   ├── messaging/kafka/
│   │   ├── security/            JWT access tokens
│   │   └── config/ logger/
│   ├── interfaces/            ④ Delivery: turns transport input into use-case calls
│   │   ├── http/
│   │   │   ├── handler/<feature>/   handler.go · dto.go · routes.go (one package per feature)
│   │   │   ├── middleware/          auth, access log, recover, CORS, security headers
│   │   │   ├── httpx/               JSON, error envelope, decoding, pagination
│   │   │   └── router.go server.go
│   │   └── messaging/           Kafka message → use case
│   └── bootstrap/             Composition root: chooses adapters, wires everything, runs processes
├── api/openapi/               OpenAPI 3.1 contract (embedded and served)
├── migrations/                Versioned SQL migrations (embedded, applied at start)
├── test/
│   ├── e2e/                     End-to-end API tests (real wiring)
│   └── architecture/            Fails the build if a layer imports what it must not
├── deploy/helm/               Kubernetes Helm chart (API, worker, Postgres, Redis, Redpanda, OpenWiFi)
├── docs/                      Architecture, feature guide, ADRs
├── Dockerfile  docker-compose.yml  Makefile  .golangci.yml  .env.example
```

Dependencies point inward only: `interfaces → application → domain`, and
`infrastructure` implements `application/port`. Only `bootstrap` knows concrete
adapters. `test/architecture` enforces this.

## Common tasks

| Task | Command |
| :--- | :--- |
| Run API / worker | `make run-api` / `make run-worker` |
| All tests / by level | `make test` · `make test-unit` · `make test-e2e` · `make test-arch` |
| Coverage | `make cover` |
| Lint / format | `make lint` · `make fmt` |
| Container image | `make docker` |
| Local stack | `make up` / `make down` |

Without `make` (for example in PowerShell), run the commands shown in the [Makefile](Makefile) directly.

## Deployment

```bash
helm upgrade --install ape-control-plane ./deploy/helm/ape-control-plane \
  --namespace ape-system --create-namespace \
  -f ./deploy/helm/ape-control-plane/values.yaml
```

Replace every `REPLACE_WITH_*` secret in the values file (or supply them from your
secret manager) before deploying. The API runs migrations on start
(`app.autoMigrate`); concurrent replicas are serialized by a database advisory lock.
Kafka topics are auto-created on first publish; in production, pre-create
`ape.config.desired.updated` with the partition count you need.
