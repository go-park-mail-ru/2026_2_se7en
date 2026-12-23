#!/usr/bin/env bash
# Produce the same binaries for the registry and the existing systemd host.
set -euo pipefail
cd "$(dirname "$0")/.."
out=$(mktemp -d)
container=
cleanup() {
  if [[ -n "$container" ]]; then docker rm "$container" >/dev/null; fi
  rm -r -- "$out"
}
trap cleanup EXIT
mkdir "$out/bin"
for service in auth messenger media; do
  image="${REGISTRY_PREFIX:?}/$service:${GITHUB_SHA:?}"
  docker build --build-arg "SERVICE=$service" -t "$image" .
  container=$(docker create "$image")
  docker cp "$container:/app/server" "$out/bin/$service"
  docker rm "$container" >/dev/null
  container=
done
CGO_ENABLED=0 go build -trimpath -o "$out/bin/migrate" ./migrations
tar -C "$out" -cf release.tar bin
