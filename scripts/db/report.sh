#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
mkdir -p docs/db-admin/reports
for service in auth messenger media; do
 sh scripts/db/compose.sh run --rm --entrypoint sh pgbadger -c \
  'pgbadger -f stderr -p "%m [%p] %q%u@%d/%a " -o "/reports/$1.html" /logs/"$1"/log/*.log' sh "$service"
done
