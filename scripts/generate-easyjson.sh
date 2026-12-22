#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
root=$PWD
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT

cp go.mod go.sum "$stage/"
find . \( -name .git -o -name vendor -o -name uploads \) -prune -o \
  -type f -name '*.go' ! -name '*_easyjson.go' ! -name '*_test.go' -print0 \
  | LC_ALL=C sort -z > "$stage/sources"
files=()
while IFS= read -r -d '' file; do
  mkdir -p "$stage/${file%/*}"
  cp "$file" "$stage/$file"
  if grep -Eq '^//easyjson:json([[:space:]]|$)' "$file"; then
    files+=("$file")
  elif [[ $? -ne 1 ]]; then
    exit 1
  fi
done < "$stage/sources"

if (( ${#files[@]} == 0 )); then
  echo 'No //easyjson:json declarations found' >&2
  exit 1
fi

cd "$stage"
go tool easyjson -stubs "${files[@]}"
go tool easyjson "${files[@]}"
for file in "${files[@]}"; do
  codec=${file%.go}_easyjson.go
  if ! cmp -s "$codec" "$root/$codec"; then cp "$codec" "$root/$codec"; fi
done
