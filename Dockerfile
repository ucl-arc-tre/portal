# ------------- DEV SECTION ----------------
FROM golang:1.27.4-alpine AS builder

RUN adduser --uid 1000 --disabled-password user && \
    apk add -U --no-cache ca-certificates

WORKDIR /app

COPY go.mod go.sum ./
COPY cmd ./cmd
COPY internal ./internal

RUN --mount=type=cache,target=/root/.cache/go-build \
  --mount=type=cache,target=/go/pkg/mod \
  CGO_ENABLED=0 go build -v -o api cmd/api/main.go && \
  CGO_ENABLED=0 go build -v -o web-frontend cmd/web-frontend/main.go

# -------------------------------------------
# Whole repo should be mounted in under /repo
FROM golang:1.27.4-alpine AS api-dev

RUN go install github.com/air-verse/air@v1.67.4

WORKDIR /repo
ENV GIN_MODE="debug"
CMD ["air", "--build.cmd", "go build -o bin/api cmd/api/main.go", "--build.entrypoint", "./bin/api", "--build.exclude_dir", "web,bin,deploy,tmp,e2e,docs", "--build.poll", "true", "--build.poll_interval", "500"]

# -------------------------------------------
# Whole repo should be mounted in under /repo
FROM node:22-alpine3.21 AS web-frontend-dev

WORKDIR /repo/web
COPY web/package.json web/package-lock.json web/eslint.config.mjs web/.env.development ./

RUN npm ci
CMD ["npm", "run", "dev", "--", "--port", "3000", "--hostname", "0.0.0.0"]

# -------------- RELEASE SECTION ------------------
FROM node:22-alpine3.20 AS web-frontend-builder

WORKDIR /app

COPY web/src src
COPY web/public public
COPY web/package-lock.json web/package.json \
  web/next.config.ts web/tsconfig.json web/.env.production web/.env.test ./

ARG NODE_ENV=production
ENV NODE_ENV=$NODE_ENV

# Will use .env.$(NODE_ENV)
# Cache npm's download cache, not node_modules: npm ci always deletes node_modules before
# installing, so a node_modules cache would never be reused.
RUN --mount=type=cache,target=/root/.npm \
  npm ci --ignore-scripts && \
  npm run build

# -------------------------------------------------
FROM scratch AS api-release

COPY --from=builder /etc/passwd /etc/passwd
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder --chmod=777 /app/api api

USER user
ENV PORT=8080
ENV GIN_MODE=release
ENTRYPOINT ["./api"]

# --------------------------------------------------------
FROM scratch AS web-frontend-release

COPY --from=builder /etc/passwd /etc/passwd
COPY --from=builder --chmod=777 /app/web-frontend /web-frontend
COPY --from=web-frontend-builder /app/out /out

USER user
ENV PORT=8080
ENV GIN_MODE=release
WORKDIR /out
ENTRYPOINT ["/web-frontend"]
