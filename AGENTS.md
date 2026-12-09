# AGENTS.md

This file provides guidance to AI coding agents when working with code in this repository.

## Overview

The UCL ARC Services Portal is a management portal that serves as a single entry point for
researchers to manage ARC services — primarily the Trusted Research Environment (TRE) and Data Safe
Haven (DSH). It handles sensitive research data, so authorization correctness and data governance
are first-order concerns.

The backend is Go (Gin + GORM + Casbin + PostgreSQL); the frontend is a statically-exported Next.js
(Pages Router) React app. The two are served behind nginx, with oauth2-proxy (Entra ID / Azure AD)
handling authentication.

## Common commands

All from the repo root unless noted. Run `make help` to list targets.

| Task                                | Command                                                                          |
| ----------------------------------- | -------------------------------------------------------------------------------- |
| Start dev environment               | `make dev` (requires `deploy/dev/oauth2-proxy.cfg` and `deploy/dev/config.yaml`) |
| Tear down dev                       | `make dev-destroy` (add `-all` to drop volumes/images)                           |
| Regenerate API code                 | `make codegen` (run after editing any `api/*.yaml`)                              |
| Go unit tests                       | `make test-unit` (`go test ./internal/...`)                                      |
| Run a single Go test                | `go test ./internal/service/projects/ -run TestName`                             |
| Integration tests (Postgres)        | `make test-integration`                                                          |
| E2E tests (Cypress + TRE API)       | `make test-e2e-release`                                                          |
| Cypress against running dev         | `make test-e2e-cypress-dev`                                                      |
| Go lint                             | run `golangci-lint run` (also a pre-commit hook)                                 |
| Web lint / format                   | `make web-lint` / `make web-format`                                              |
| psql shell in dev                   | `make dev-psql`                                                                  |
| Frontend dev/build/lint (in `web/`) | `npm run dev` / `npm run build` / `npm run lint`                                 |

Integration tests are gated by a build tag and only run via `make test-integration` (they need a
real Postgres); files are named `*integration_test.go`.

Pre-commit hooks run `codegen`, `gofmt`, `go mod tidy`, golangci-lint, detect-secrets, web-lint, and
web-format. Install with `pre-commit install`. **`make codegen` runs on every commit**, so generated
files must be checked in and in sync.

## Architecture

### Three APIs, one binary

`cmd/api/main.go` builds a single Gin server exposing three API surfaces, each defined by an OpenAPI
spec in `api/` and each with its own auth scheme and middleware stack:

- **web** (`api/web.yaml`, the large one) — the browser-facing API. Auth comes from oauth2-proxy
  headers (`X-Forwarded-Preferred-Username`, `X-Forwarded-Email`); middleware chain is Secure →
  SetUser → Authz → RateLimit.
- **tre** (`api/tre.yaml`) — machine API for the TRE, protected by HTTP Basic Auth
  (`config.TREUserAccounts()`).
- **dsh** (`api/dsh.yaml`) — Data Safe Haven API, protected by JWT (`middleware.NewJWT()`), plus
  body-size limit and rate limiting.

`cmd/web-frontend/main.go` is a separate, tiny Gin binary that serves the statically-exported
Next.js build (mounts each `*.html` as a route).

### Code generation is the contract

The OpenAPI specs are the source of truth. `make codegen`:

- generates Go server stubs + types into `internal/openapi/{web,tre,dsh}/main.gen.go` via
  `oapi-codegen`,
- generates the TypeScript client into `web/src/openapi` via `@hey-api/openapi-ts`.

**To add or change an endpoint: edit the relevant `api/*.yaml`, run `make codegen`, then implement
the generated handler interface.** Never hand-edit `*.gen.go` files.

### Backend layering (`internal/`)

Request flow: `router` → `middleware` → `handler/{web,tre,dsh}` → `service/*` → GORM/`graceful` (DB)
and `controller/*` (external systems).

- **`handler/`** — thin: implements the generated OpenAPI interface, pulls the user via
  `middleware.GetUser(ctx)`, does role checks via `rbac`, converts between `service` domain types
  and `openapi` types, and delegates business logic to a service. `handler/web/main.go` wires all
  services into the `Handler` struct.
- **`service/`** — business logic, one package per domain (`agreements`, `audit`, `auth`,
  `environments`, `notifications`, `projects`, `studies`, `tokens`, `users`). Each exposes a `New()`
  returning a `*Service` that holds a `*gorm.DB` (from `graceful.NewDB()`) and dependencies. Some
  define an `Interface` for mocking.
- **`controller/`** — wrappers around external systems: `entra` (Microsoft Graph — user invites,
  email notifications), `myservices` (UCL MyServices — submitting user feedback; client generated
  from its own `api.yaml`, disabled unless configured) and `s3` (AWS SDK / SeaweedFS in dev).
- **`types/`** — GORM models and shared domain types. All models must be registered in
  `graceful.InitDB()` for `AutoMigrate`.
- **`config/`** — koanf-based config loaded from `config.yaml`; access via package-level getters
  (e.g. `config.EntraCredentials()`, `config.BaseWebURL`).
- **`tasks/`** — daily scheduled jobs via gocron with a GORM-backed distributed lock, registered in
  `tasks/main.go`: expiry checks (`expiry_checks.go` — assets, contracts, training, study sign-off,
  project access review), user attribute refresh (`users.go`), and audit-log upload to S3
  (`audit.go`). Some are gated by config flags.
- **`graceful/`** — DB singleton + migration (`db.go`) and graceful HTTP serving (`serve.go`).

### Authorization (Casbin RBAC)

Authorization lives in `internal/rbac/` and is enforced centrally by `middleware.NewWebAuthz` for
the web API. It uses Casbin with a GORM adapter (policies persisted in Postgres). The model matches
`(subject, object, action)` where action is `read` for GET/HEAD and `write` otherwise, with
`keyMatch2` path matching.

Key concepts:

- **Static roles** (`rbac/main.go`): `Admin`, `Base`, `Staff`, `ApprovedResearcher`,
  `ApprovedStaffResearcher`, `InformationAssetAdministrator`, `TreOpsStaff`, `IGOpsStaff`,
  `IGAdmin`, `DSHOpsStaff`. The config-assigned ones (`ConfigRoleNames`: `Admin`, `TreOpsStaff`,
  `IGOpsStaff`, `IGAdmin`, `DSHOpsStaff`) are granted to users listed in `config.yaml`. Every user
  gets `Base` on first request.
- **Dynamic roles** are recomputed per request in `middleware/user.go` (`setDynamicRoles`) — e.g.
  `Staff` is derived from Entra group membership; external users get no dynamic roles.
- **Per-resource roles**: study- and project-scoped roles are encoded as role strings (e.g.
  study-owner for `studyId`) with policies granting `*` on `/studies/{id}` and `/studies/{id}/*`.
  Study owners inherit project-owner roles via Casbin role-binding inheritance
  (`AddProjectTreOwnerRole`, `AddChildRole`). See `rbac/study.go` and `rbac/project.go`.
- Users are resolved and cached (1h LRU) in `middleware/user.go`; external vs. internal users are
  distinguished by `entra.IsExternalUsername`.

When adding endpoints, ensure a corresponding Casbin policy grants access, or the endpoint
returns 403. Handlers also frequently do explicit `rbac.HasRole` checks to branch behavior (e.g.
admins see all projects, others see only owned ones).

### Domain model

Core entities (see `web/public/entity_diagram.drawio.svg` and `graceful.InitDB()`): `User` → has
`Agreement` confirmations, `TrainingRecord`, `Attributes`; `Study` (with owners/admins, agreements,
`Asset`s, `Contract`s) → contains `Project` / `ProjectTRE` (bound to an `Environment`). Agreements
are versioned Markdown documents in `service/agreements/*.md`.

### Frontend (`web/`)

Next.js **Pages Router** (not App Router), statically exported. Key dirs under `web/src/`:

- `pages/` — routes (`index.tsx`, `studies/`, `projects/`, `assets/`, `contracts/`, `people/`,
  `profile/`, `metrics/`, `glossary/`, plus `_app.tsx`/`_document.tsx`).
- `components/` — grouped by domain (`studies`, `projects`, `contracts`, `people`, `profile`,
  `assets`, `metrics`, `index`, `meta`, `nav`, `layout`, `ui`, `shared`).
- `openapi/` — **generated** TS client; do not edit by hand.
- `hooks/useAuth.tsx`, `lib/errorHandler.ts` — auth state and shared error handling.
- UI primitives come from `uikit-react-public`; forms use `react-hook-form`.

Env files (`.env.development`, `.env.production`, `.env.test`) are committed and **public** (static
export) — never put secrets in them.

## Conventions

- **Errors**: services return typed errors via the `types` package helpers —
  `types.NewErrClientInvalidObjectF` (→ 400), `types.NewErrServerError` / `types.NewErrFromGorm`,
  etc. Handlers translate these to HTTP responses (`setError` in `handler/web/responses.go`). Prefer
  these over raw `errors.New`.
- **DB access**: always go through `graceful.NewDB()` (singleton, pooled). New models must be added
  to the `models` slice in `graceful.InitDB()`. Schema changes use GORM `AutoMigrate`;
  irreversible/manual migrations are done explicitly in `InitDB` (see `migrateProjectStatus`).
- **Audit trail**: state changes with governance significance (e.g. study review feedback, training
  updates) are recorded as `types.AuditEvent` via `service/audit` helpers, called inside the same DB
  transaction as the change.
- **Logging**: `zerolog` (`github.com/rs/zerolog/log`), structured
  (`log.Err(err).Any(...).Msg(...)`).
- **Validation**: shared regex/patterns in `internal/validation/`.
