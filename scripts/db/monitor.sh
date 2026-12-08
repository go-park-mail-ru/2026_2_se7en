#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
ids=$(sh scripts/db/compose.sh ps -q auth messenger media auth-db messenger-db media-db)
[ -n "$ids" ] || { echo 'Start the homework stack first' >&2; exit 1; }
docker stats "$@" $ids
