# AGENTS.md

UCL ARC Services Portal: a Go API (Gin, GORM, Casbin, PostgreSQL) plus a statically exported Next.js
frontend in `web/`, behind nginx and oauth2-proxy (Entra ID). It manages governance of sensitive
research data (studies, assets, contracts, TRE/DSH projects), so authorization and audit correctness
matter more than anything else.

## Commands

Run from the repo root unless a `cd` is shown. `make help` lists all Make targets.

### Setup

```bash
pre-commit install              # hooks = the checks CI's Lint workflow runs
cd web && npm ci                # set CYPRESS_INSTALL_BINARY=0 if you don't need Cypress (CI does)
```

Toolchain: Go from `go.mod` (CI uses `go-version-file: go.mod`), Node 26 (CI), Docker.

### Local dev stack

```bash
cp deploy/dev/config.sample.yaml deploy/dev/config.yaml               # fill in
cp deploy/dev/oauth2-proxy.sample.cfg deploy/dev/oauth2-proxy.cfg     # fill in (Entra app creds)
make dev            # runs codegen, then docker compose up --build; open http://localhost:8000
make dev-destroy    # make dev-destroy-all also removes volumes and images
make dev-psql       # psql into the dev database
```

### Code generation

```bash
make codegen        # go generate ./... (oapi-codegen) && cd web && npm run openapi-ts
```

### Test

```bash
make test-unit                                                       # CI "unit" job: go test ./internal/... + web node tests
go test ./internal/service/projects/ -run TestValidateRedcapLinkIDs -v   # one Go test
cd web && node --import tsx --test src/lib/riskScoreCalculations.test.ts # one web test file
make test-integration                                                # CI "integration" job: Postgres in Docker, -tags=integration
make test-e2e-release                                                # CI "e2e" job: Cypress vs release build (needs Entra secrets)
make test-e2e-cypress-dev                                            # Cypress against a running `make dev`
```

### Lint & format

```bash
pre-commit run --all-files      # exactly what CI runs
golangci-lint run --timeout=5m --new-from-merge-base=origin/main ./cmd/... ./internal/...
gofmt -s -l cmd internal        # list unformatted files (hook runs gofmt -s -w)
go mod tidy
make web-lint                   # eslint
make web-format                 # prettier --write; check only: cd web && npx prettier --check .
```

### Build

```bash
go build ./cmd/api ./cmd/web-frontend
cd web && npm run build                         # static export to web/out/
docker build --target api-release .             # what CI's Images workflow builds
docker build --target web-frontend-release .
```

<!-- unverified: the docker build commands were not run by the agent -->

## Critical rules

1. **API changes start in the OpenAPI spec.** Edit `api/web.yaml`, `api/tre.yaml` or `api/dsh.yaml`,
   run `make codegen`, then implement the new method on the generated `ServerInterface` in
   `internal/handler/<api>/`. Commit the regenerated files: the `codegen` pre-commit hook runs on
   every commit, so CI fails on drift.
2. **Never hand-edit generated code:** `internal/openapi/{web,tre,dsh}/main.gen.go`,
   `internal/controller/myservices/main.gen.go`, `web/src/openapi/`.
3. **Web endpoints are denied by default.** `middleware.NewWebAuthz` enforces Casbin policies from
   `internal/rbac/`. Every new route needs a policy, and in-handler checks such as `rbac.HasRole`
   and `rbac.HasAnyListedRole` are added on top of it, not used instead of it.
4. **Register new GORM models** in the `models` slice of `graceful.InitDB()`
   (`internal/graceful/db.go`). AutoMigrate runs at startup. Column drops and data rewrites go in
   `internal/graceful/migrate.go` and are called from `InitDB`. They must be guarded so they are
   safe to run on every start (see `migrateContracts`).
5. **Audit governance actions in the same transaction.** Use `internal/service/audit` helpers
   (`audit.LogStudyCreation(tx, ...)`, `LogProjectTREApproval`, …) with the same `tx` as the change.
6. **Everything in `web/.env.*` is public.** The frontend is a static export, so nothing secret goes
   there.
7. **Never deploy or release.** Merging to `main` builds and pushes images to GHCR, and staging
   deploys from that automatically. Production releases are git tags created by the team. Not
   verified by agent.

## Project layout

```
api/                     OpenAPI specs; source of truth for all three APIs
cmd/api/                 one Gin binary serving web, tre and dsh APIs (middleware wiring lives here)
cmd/web-frontend/        serves web/out/ in release images
internal/handler/{web,tre,dsh}/   implement generated interfaces; thin
internal/service/<domain>/        business logic (studies, projects, users, notifications, audit, ...)
internal/controller/     clients for external systems: entra (MS Graph), myservices, s3
internal/rbac/           Casbin model, static roles, per-study/project roles
internal/middleware/     secure headers, user resolution, authz, rate limit, JWT, body size
internal/types/          GORM models, domain types, typed errors
internal/graceful/       DB singleton, InitDB, migrations, graceful serve
internal/tasks/          scheduled gocron jobs (expiry checks, audit upload to S3)
internal/testutils/      mocks + docker-compose for integration tests
web/src/pages/           Next.js Pages Router routes
web/src/components/<domain>/   UI per domain; ui/ and shared/ for reusable pieces
web/cypress/e2e/         pages/ (mocked API), integration/ (real backend), accessibility/ (axe)
deploy/dev/, e2e/        docker compose stacks for `make dev` and release e2e
docs/                    design docs, C4 model, service onboarding
```

The three APIs authenticate differently (`cmd/api/main.go`):

- **web:** oauth2-proxy headers (`X-Forwarded-Preferred-Username`, `X-Forwarded-Email`) →
  `NewWebSetUser` → `NewWebAuthz` → `NewWebRateLimit`.
- **tre:** HTTP Basic Auth (`config.TREUserAccounts()`).
- **dsh:** JWT (`middleware.NewJWT()`).

## Code style & conventions

- **Handler shape:** `user := middleware.GetUser(ctx)`, then role checks, then a service call. On
  failure, call `setError(ctx, err, "msg")` and `return`. Use `bindJSONOrSetError` and
  `parseUUIDOrSetError` from `internal/handler/web/responses.go`. Keep business logic out of
  handlers.
- **Errors:** services return typed errors from `internal/types/errors.go`:
  `NewErrClientInvalidObject[F]` (client error), `NewNotFoundError[F]`, `NewErrServerError[F]`,
  `NewErrFromGorm(err, msg)`. `setError` maps them to HTTP status codes.
- **Services:** one package per domain, each with a `New()` constructor. Put an `Interface` in
  `interface.go` when another package needs to mock it (`service/users`, `service/notifications`,
  `controller/entra`, `controller/s3/*`).
- **DB:** get connections from `graceful.NewDB()`, the pooled singleton.
- **Logging:** `github.com/rs/zerolog/log` with structured fields.
- **Frontend:** call the API only through the generated `@/openapi` client. Handle failures with
  `responseIsError` / `extractErrorMessage` (`web/src/lib/errorHandler.ts`). Get auth state from
  `web/src/hooks/useAuth.tsx`. Use `uikit-react-public` for components and `react-hook-form` for
  forms.
- **PRs:** target `main`, squash-merged, and the subject gets `(#NNN)` appended. Fill in the PR
  template: `Resolves #N`, docs updated, screenshots for UI changes.

## Testing

- **Go unit:** `*_test.go` beside the code, using `testify` (`assert`, `require`, `mock`) and
  table-driven `t.Run` subtests. No database.
- **Go integration:** files start with `//go:build integration` (`integration_test.go` in services,
  plus `internal/tasks/audit_test.go`). Each test calls `mockdb.NewTestDBSchema(t, migrate)` to get
  an isolated Postgres schema. Each package defines its own `migrate(db)` that AutoMigrates only the
  models it needs. `make test-integration` only runs `./internal/service/...` and
  `./internal/tasks/...`. Tagged tests elsewhere never run.
- **Mocks:** shared ones live in
  `internal/testutils/{mockdb,mockusers,mockcontrollers,mocknotifications}`.
- **Web unit:** Node's built-in test runner with `tsx`. Files are `*.test.ts` next to the source.
- **Cypress:** `pages/` specs stub the API with JSON in `web/cypress/fixtures/`. `integration/`
  specs hit the real backend and must clean up the data they create. CI logs in as real Entra bot
  accounts, one per role.
- **Before calling a change done:** `make test-unit` and `pre-commit run --all-files` must pass. Run
  `make test-integration` for service or DB changes. Add Cypress coverage for new UI flows.

## What NOT to do

- Don't commit spec changes without regenerating, and don't edit `*.gen.go` or `web/src/openapi/`.
- Don't lint Go with a bare `./...`. `web/node_modules` contains third-party Go code, so pre-commit
  restricts linting to `./cmd/... ./internal/...`.
- Don't swap the `golangci-lint-full` hook for the stock `golangci-lint` hook. It only checks
  against HEAD and finds nothing in CI.
- Don't add `docker/setup-buildx-action` to `test.yml`. It changes the builder and silently bypasses
  the BuildKit cache-mount caching.
- Don't commit `*.cfg`, `config*.yaml`, `web/cypress.env.json` or `tmp*` files. Only `*.sample.*`
  variants are tracked.
- Don't commit anything `detect-secrets` flags. Fake test credentials get an inline
  `# pragma: allowlist secret`, and the baseline is `.github/.secrets.baseline`.
- Don't push, tag, or publish images.

## Secrets & environment

No secrets live in the repo. Create local files from the samples. They're gitignored.

- `deploy/dev/config.yaml` (from `config.sample.yaml`): role username lists, `db.dsn`, `s3.*` access
  keys, `entra.{tenant_id,client_id,client_secret}`, `tre.users`, `myservices`.
- `deploy/dev/oauth2-proxy.cfg` (from `oauth2-proxy.sample.cfg`): `cookie_secret`, `client_id`,
  `client_secret`, OIDC issuer.
- `e2e/config.yaml`, `e2e/oauth2-proxy.cfg`: same shape. CI generates them in `test.yml`.
- `web/cypress.env.json` (from `cypress.sample.env.json`): bot usernames and passwords per role.
- `DATABASE_URL`: used by integration tests and set by `internal/testutils/docker-compose.yaml`.
- CI secrets live in GitHub environments:
  `OAUTH2PROXY_{COOKIE_SECRET,CLIENT_ID,CLIENT_SECRET,TENANT_ID}` and `CYPRESS_BOT_*_PASSWORD`
  (environment `e2e`), plus `CLAUDE_API_KEY` (environment `claude`).
- Entra credentials for local login come from a senior team member (README).
