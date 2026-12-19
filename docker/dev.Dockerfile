# Imagen de desarrollo de Bisontontos (Go + SvelteKit + herramientas).
# Uso: ./scripts/dev.sh <comando> (o los targets del Makefile).

FROM golang:1.27.5-bookworm AS gotoolchain

FROM node:24-bookworm

COPY --from=gotoolchain /usr/local/go /usr/local/go

ENV PATH="/go/bin:/usr/local/go/bin:${PATH}" \
    GOROOT=/usr/local/go \
    GOTOOLCHAIN=local \
    GOPATH=/go \
    GOCACHE=/go-cache \
    GOMODCACHE=/go/pkg/mod \
    npm_config_cache=/npm-cache \
    HOME=/tmp/dev-home

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        git \
        curl \
        sqlite3 \
        make \
        jq \
    && rm -rf /var/lib/apt/lists/*

RUN go install golang.org/x/tools/gopls@v0.25.0 \
    && go install golang.org/x/vuln/cmd/govulncheck@v1.11.0 \
    && go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 \
    && rm -rf /go/pkg /go-cache/*

RUN mkdir -p /go /go-cache /npm-cache /tmp/dev-home /work \
    && chmod 1777 /go /go-cache /npm-cache /tmp/dev-home /work \
    && chmod -R a+rwX /go /go-cache /npm-cache

WORKDIR /work
