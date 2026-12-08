#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
exec docker compose --env-file .env.hw3 -p se7en-hw3 "$@"
