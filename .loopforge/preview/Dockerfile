# syntax=docker/dockerfile:1
# LoopForge preview image, built from this checkout (context: repository root).
# Two targets share the build stages:
#   platform  the server only (no agent CLIs, no Docker CLI): UI and API acceptance
#   init      postgres:17 plus loopforge-account and the PostgreSQL seed scripts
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
# platforms are not needed where nothing executes SOP nodes.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out && go build -trimpath -ldflags='-s -w' -o /out/ ./cmd/agentflow ./cmd/loopforge-account

FROM postgres:17 AS init
COPY --from=build /out/loopforge-account /usr/local/bin/loopforge-account
COPY migrations/postgres/ /migrations/

FROM debian:bookworm-slim AS platform
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl git \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/agentflow /app/bin/agentflow
COPY LICENSE THIRD_PARTY_NOTICES.md /app/
ENV PATH="/app/bin:${PATH}"
# Corner label: the commit of this checkout, as in the release image.
ARG LOOPFORGE_COMMIT=
RUN --mount=type=bind,source=.,target=/ctx,ro sh /ctx/scripts/image-commit.sh /ctx /app/loopforge-commit
EXPOSE 8080
ENTRYPOINT ["/app/bin/agentflow"]
