#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
output=${1:-coverage.out}
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
go test -coverpkg=./... -coverprofile="$work/raw" ./...

module=$(go list -m)
awk -F: -v prefix="$module/" '
  NR == 1 { if ($0 !~ /^mode: (set|count|atomic)$/) exit 1; print; next }
  {
    path = $1
    if (index(path, prefix) != 1) exit 1
    if (!(path in generated)) {
      file = substr(path, length(prefix) + 1)
      generated[path] = 0
      while ((readline = (getline line < file)) > 0) {
        if (line ~ /^\/\/ Code generated .* DO NOT EDIT\.$/) { generated[path] = 1; break }
        if (line ~ /^package[[:space:]]/) break
      }
      close(file)
      if (readline < 0) { print "Cannot read " file > "/dev/stderr"; exit 1 }
    }
    if (!generated[path]) print
  }
' "$work/raw" > "$work/filtered"
go tool cover -func="$work/filtered"
mv -- "$work/filtered" "$output"
