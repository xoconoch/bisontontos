#!/usr/bin/env bash
# Ejecuta herramientas de desarrollo dentro de un contenedor Docker.
# Uso:
#   ./scripts/dev.sh shell
#   ./scripts/dev.sh test
#   ./scripts/dev.sh build
#   ./scripts/dev.sh lint
#   ./scripts/dev.sh web-ci
#   ./scripts/dev.sh web-build
#   ./scripts/dev.sh web-dev
#   ./scripts/dev.sh go-run
#   ./scripts/dev.sh <comando...>
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE="${DEV_IMAGE:-bisontontos-dev:local}"
DOCKERFILE="$ROOT/docker/dev.Dockerfile"
GO_VOLUME="${DEV_GO_VOLUME:-bisontontos-dev-go}"
GOCACHE_VOLUME="${DEV_GOCACHE_VOLUME:-bisontontos-dev-gocache}"
NPM_VOLUME="${DEV_NPM_VOLUME:-bisontontos-dev-npm}"

build_image() {
  local build_args=(
    -f "$DOCKERFILE"
    -t "$IMAGE"
  )

  # En sandboxes Linux el daemon suele estar detrás del proxy del entorno;
  # pasamos el proxy al build para que apt/go/npm puedan descargar.
  if [ "$(uname -s)" = "Linux" ] && [ -z "${DEV_DOCKER_BUILD_NETWORK+x}" ]; then
    build_args+=(--network=host)
  elif [ -n "${DEV_DOCKER_BUILD_NETWORK:-}" ]; then
    build_args+=(--network="$DEV_DOCKER_BUILD_NETWORK")
  fi

  local v
  for v in HTTP_PROXY HTTPS_PROXY NO_PROXY http_proxy https_proxy no_proxy; do
    if [ -n "${!v:-}" ]; then
      build_args+=(--build-arg "$v=${!v}")
    fi
  done

  docker build "${build_args[@]}" "$ROOT"
}

if [ "${DEV_REBUILD:-0}" = "1" ] || ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
  build_image
fi

run_dev() {
  local with_ports="$1"
  shift

  local docker_args=(
    --rm
    -i
    --user "$(id -u):$(id -g)"
    -v "$ROOT:/work"
    -w /work
    -v "$GO_VOLUME:/go"
    -v "$GOCACHE_VOLUME:/go-cache"
    -v "$NPM_VOLUME:/npm-cache"
  )

  if [ -t 0 ] && [ -t 1 ]; then
    docker_args+=(-t)
  fi

  if [ "$with_ports" = "1" ]; then
    docker_args+=(-p 8080:8080 -p 5173:5173)
  fi

  docker run "${docker_args[@]}" "$IMAGE" "$@"
}

cmd="${1:-shell}"
if [ "$#" -gt 0 ]; then
  shift
fi

case "$cmd" in
  shell)
    run_dev 0 bash "$@"
    ;;
  test)
    run_dev 0 go test ./...
    ;;
  build)
    run_dev 0 go build -tags nodynamic -buildvcs=false -o bisontontos .
    ;;
  lint)
    run_dev 0 golangci-lint run
    ;;
  vet)
    run_dev 0 go vet ./...
    ;;
  web-ci)
    run_dev 0 npm --prefix web ci
    ;;
  web-build)
    run_dev 0 npm --prefix web run build
    ;;
  web-dev)
    run_dev 1 npm --prefix web run dev -- --host 0.0.0.0
    ;;
  go-run)
    run_dev 1 go run .
    ;;
  help|-h|--help)
    sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'
    ;;
  *)
    run_dev 0 "$cmd" "$@"
    ;;
esac
