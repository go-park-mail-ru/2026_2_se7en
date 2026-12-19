#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
out=$(realpath -m "${1:?Usage: perf_test/prepare.sh DIRECTORY}")
mkdir -p "$out"
export CGO_ENABLED=0
go build -o "$out/auth" ./cmd/auth

baseline=$(mktemp -d)
trap 'rm -rf -- "$baseline"' EXIT
git archive 008ebeb | tar -x -C "$baseline"
(cd "$baseline" && go build -o "$out/messenger-baseline" ./cmd/messenger)
cp "$baseline/internal/messenger/repository/chat/message.go" "$out/message-baseline.go"
cp "$baseline/internal/messenger/repository/chat/chat.go" "$out/chat-baseline.go"

go build -o "$out/messenger-optimized" ./cmd/messenger
message=internal/messenger/repository/chat/message.go
cp "$message" "$out/message-optimized.go"

cp "$message" "$baseline/$message"
patch --silent -d "$baseline" -p1 < perf_test/iteration1.patch
(cd "$baseline" && go build -o "$out/messenger-iteration1" ./cmd/messenger)
cp "$baseline/$message" "$out/message-iteration1.go"

GOBIN="$out" go install github.com/tsenart/vegeta/v12@v12.13.0
