#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
for service in auth messenger media; do
 sh scripts/db/compose.sh exec -T "$service-db" sh /etc/se7en/postgres/bootstrap.sh
done
