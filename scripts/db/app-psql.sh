#!/bin/sh
set -eu
service=${1:?Usage: app-psql.sh auth|messenger|media [psql options]}
shift
case "$service" in auth|messenger|media) ;; *) exit 2 ;; esac
exec sh "$(dirname "$0")/compose.sh" exec -T "$service-db" sh -c '
 export PGPASSWORD="$APP_DB_PASSWORD"
 export PGAPPNAME="hw3-check"
 exec psql -X -h 127.0.0.1 -U "${POSTGRES_DB}_app" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 "$@"
' sh "$@"
