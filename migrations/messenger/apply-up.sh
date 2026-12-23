#!/bin/sh
set -eu

cd "$(dirname "$0")"
up=$(mktemp)
trap 'rm -f "$up"' EXIT

for migration in 008_message_views.sql 009_channel_comments.sql; do
    awk '/^---- create above \/ drop below ----$/ { found = 1; exit } { print } END { if (!found) exit 1 }' "$migration" >> "$up"
done

psql -X --set=ON_ERROR_STOP=1 --single-transaction --file="$up"
