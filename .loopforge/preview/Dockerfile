# syntax=docker/dockerfile:1
# LoopForge preview image, built from this checkout (context: repository root).
# One image serves both services: the server (no agent CLIs, no Docker CLI) for
# UI and API acceptance, plus loopforge-account, psql and the PostgreSQL seed
# scripts for the one-shot init service. No base declares a VOLUME, so nothing
# here creates anonymous volumes that `down -v` would leave behind.
# Debian/glibc bases throughout: preview hosts run old kernels (CentOS 7 / 3.10)
# where musl images can trip the default seccomp profile.
FROM node:22-bookworm-slim AS chatbot
WORKDIR /src
ARG NPM_CONFIG_REGISTRY=https://registry.npmjs.org/
ENV NPM_CONFIG_REGISTRY=${NPM_CONFIG_REGISTRY}
COPY chatbot/package.json chatbot/package-lock.json chatbot/
RUN --mount=type=cache,target=/root/.npm npm --prefix chatbot ci --include=dev --no-audit --no-fund
COPY chatbot/ chatbot/
COPY web/app/ web/app/
RUN npm --prefix chatbot run build && test -f web/native-chat/index.html

FROM golang:1.26.11-bookworm AS build
WORKDIR /src
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY} CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY --exclude=.git . .
COPY --from=chatbot /src/web/native-chat/ web/native-chat/
# Only the server and the account command: runner and gate binaries for other
# platforms are not needed where nothing executes SOP nodes. Keep the flags in
# step with scripts/build-binaries.sh.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out && go build -trimpath -ldflags='-s -w' -o /out/ ./cmd/agentflow ./cmd/loopforge-account

FROM debian:bookworm-slim
# psql 15 runs the plain SQL seed scripts against the PostgreSQL 17 server.
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl git postgresql-client \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/ /app/bin/
COPY migrations/postgres/ /migrations/
COPY LICENSE THIRD_PARTY_NOTICES.md /app/
ENV PATH="/app/bin:${PATH}"
# Corner label: the commit of this checkout, as in the release image.
ARG LOOPFORGE_COMMIT=
RUN --mount=type=bind,source=.,target=/ctx,ro sh /ctx/scripts/image-commit.sh /ctx /app/loopforge-commit
EXPOSE 8080
ENTRYPOINT ["/app/bin/agentflow"]
