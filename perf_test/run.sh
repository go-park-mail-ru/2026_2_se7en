#!/usr/bin/env bash
set -euo pipefail
umask 077

here=$(cd "$(dirname "$0")" && pwd)
repo=$(dirname "$here")
bin=$(realpath "${1:?Usage: perf_test/run.sh BIN_DIR RUN_DIR [all|baseline|baseline-read|iteration1|optimized]}")
run=$(realpath -m "${2:?Specify a run directory outside the repository}")
phase=${3:-all}
case "$phase" in all|baseline|baseline-read|iteration1|optimized) ;; *) exit 2 ;; esac
pg=${PG_BIN:-$(pg_config --bindir)}
pg_port=${PG_PORT:-25432}
auth_port=${AUTH_PORT:-28010}
msg_port=${MESSENGER_PORT:-28020}
auth_grpc=$((auth_port + 100))
messenger_grpc=$((msg_port + 100))
media_grpc=$((messenger_grpc + 1))
auth=http://127.0.0.1:$auth_port
messenger=http://127.0.0.1:$msg_port
workers=${WORKERS:-1}
seconds=${READ_DURATION:-15s}
write_rate=${WRITE_RATE:-0}
count=100000
fresh=false
[[ "$phase" != all && "$phase" != baseline ]] || fresh=true
mkdir -p "$run"
cd "$run"
exec 9>.lock
flock -n 9

stop_messenger() {
    if [[ -n ${messenger_pid:-} ]]; then
        kill "$messenger_pid" 2>/dev/null || true
        wait "$messenger_pid" || true
        unset messenger_pid
    fi
}

cleanup() {
    stop_messenger
    if [[ -n ${auth_pid:-} ]]; then
        kill "$auth_pid" 2>/dev/null || true
        wait "$auth_pid" || true
    fi
    if [[ ${pg_started:-0} == 1 ]]; then
        "$pg/pg_ctl" -D "$run/pgdata" -m fast -w stop >/dev/null
    fi
    if [[ -n ${guard_pid:-} ]]; then
        kill "$guard_pid" 2>/dev/null || true
        wait "$guard_pid" || true
    fi
    rm -f -- "$run/targets.get"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

probe() {
    local url metric
    for url in ${PROD_PROBES:-}; do
        metric=$(curl --insecure --fail --silent --show-error --max-time 1 --output /dev/null \
                      --write-out '%{http_code} %{time_total}' "$url") || return 1
        printf '%s %s %s\n' "$(date -u +%FT%TZ)" "$url" "$metric" >> production-health.log
        [[ "$metric" == '200 '* ]] || return 1
    done
}

if [[ -n ${PROD_PROBES:-} ]]; then
    probe
    runner=$$
    (
        while sleep 3; do
            if ! probe; then
                printf '%s failed probe; stopping benchmark\n' "$(date -u +%FT%TZ)" >> production-health.log
                kill -TERM -- "-$runner" 2>/dev/null || kill -TERM "$runner"
                exit 1
            fi
        done
    ) &
    guard_pid=$!
fi

db() {
    local database=$1
    shift
    "$pg/psql" -X -v ON_ERROR_STOP=1 -h "$run" -p "$pg_port" -U perf_owner -d "$database" "$@"
}

if "$fresh"; then
    [[ ! -e pgdata ]] || { echo "Use a fresh run directory for baseline." >&2; exit 1; }
    APP_DB_PASSWORD=$(python3 -c 'import secrets; print(secrets.token_hex(24))')
    CSRF_SECRET=$(python3 -c 'import secrets; print(secrets.token_hex(32))')
    printf '%s\n%s\n' "$APP_DB_PASSWORD" "$CSRF_SECRET" > credentials
    "$pg/initdb" -D pgdata -U perf_owner --auth-local=trust --auth-host=scram-sha-256 > initdb.log
else
    [[ -s session.json ]]
    { read -r APP_DB_PASSWORD; read -r CSRF_SECRET; } < credentials
fi

"$pg/pg_ctl" -D "$run/pgdata" -l "$run/postgres.log" -w start -o \
    "-h 127.0.0.1 -p $pg_port -k '$run' -c max_connections=35 -c shared_buffers=96MB -c dynamic_shared_memory_type=mmap -c shared_preload_libraries=pg_stat_statements"
pg_started=1
if "$fresh"; then
    export APP_DB_PASSWORD
    for name in auth messenger; do
        db postgres -c "CREATE DATABASE $name" >/dev/null
        schema="$repo/migrations/$name/001_init.sql"
        [[ "$name" != messenger ]] || schema="$here/init.sql"
        db "$name" -f "$schema" >/dev/null
        db "$name" -v db_name="$name" -v app_role="${name}_app" \
            -c '\getenv app_password APP_DB_PASSWORD' -f "$repo/deploy/postgres/roles/common.sql" \
            -f "$repo/deploy/postgres/roles/$name.sql" >/dev/null
    done
fi

export CSRF_SECRET LOG_LEVEL=warn ORIGINS="$messenger"
export AUTH_GRPC_ADDR="127.0.0.1:$auth_grpc" AUTH_GRPC_TARGET="127.0.0.1:$auth_grpc"
export MESSENGER_GRPC_ADDR="127.0.0.1:$messenger_grpc" MESSENGER_GRPC_TARGET="127.0.0.1:$messenger_grpc"
export MEDIA_GRPC_TARGET="127.0.0.1:$media_grpc"

await_health() {
    for _ in {1..50}; do
        if curl -fs --max-time 1 "$1/health" >/dev/null; then return; fi
        sleep 0.1
    done
    echo "Service failed startup: $1" >&2
    return 1
}

ADDR="127.0.0.1:$auth_port" DATABASE_URL="postgres://auth_app:$APP_DB_PASSWORD@127.0.0.1:$pg_port/auth?sslmode=disable" \
    "$bin/auth" > auth.log 2>&1 &
auth_pid=$!
await_health "$auth"

start_messenger() {
    ADDR="127.0.0.1:$msg_port" DATABASE_URL="postgres://messenger_app:$APP_DB_PASSWORD@127.0.0.1:$pg_port/messenger?sslmode=disable" \
        "$bin/messenger-$1" > "messenger-$1.log" 2>&1 &
    messenger_pid=$!
    await_health "$messenger"
}

attack() {
    "$bin/vegeta" attack -workers="$workers" -max-workers="$workers" \
        -timeout=5s -max-body=0 -redirects=0 "$@"
}

report() {
    local label=$1 expected=$2 requests=${3:-0}
    local input=$label.bin
    if [[ "$label" == create ]]; then
        "$bin/vegeta" encode "$input" |
            jq -c 'select(.method != "" or .error != "no targets to attack")' > create.requests.jsonl
        input=create.requests.jsonl
    fi
    "$bin/vegeta" report -type=json "$input" > "$label.json"
    "$bin/vegeta" report "$input" | tee "$label.txt"
    jq -e --arg code "$expected" --argjson count "$requests" \
        '.success == 1 and (.status_codes | keys) == [$code] and ($count == 0 or .requests == $count)' \
        "$label.json" >/dev/null
    rm -- "$label.bin"
    [[ "$label" != create ]] || rm -- "$input"
}

inspect_history() {
    local label=$1 mode
    for mode in force_custom_plan force_generic_plan; do
        python3 "$here/explain.py" "$label" "$bin" session.json "$mode" | \
            db messenger > "$label-$mode.plan.txt"
    done
}

read_history() {
    local label=$1 trial
    python3 "$here/workload.py" snapshot session.json > "$label.snapshot"
    [[ "$label" == baseline ]] || cmp baseline.snapshot "$label.snapshot"
    python3 "$here/workload.py" targets session.json 0 > targets.get
    attack -rate=0 -duration=5s -targets=targets.get > /dev/null
    db messenger -c 'SELECT pg_stat_statements_reset()' >/dev/null
    for trial in 1 2 3; do
        attack -rate=0 -duration="$seconds" -targets=targets.get > "$label-$trial.bin"
        report "$label-$trial" 200
    done
    db messenger --csv -c "
        SELECT calls, round(mean_exec_time::numeric, 3) AS mean_ms,
            round(max_exec_time::numeric, 3) AS max_ms, rows,
            shared_blks_hit, shared_blks_read, temp_blks_written, query
        FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 10" > "$label-db.csv"
    inspect_history "$label"
    probe
}

if "$fresh"; then
    {
        date -u +%FT%TZ
        uname -srmo
        lscpu | awk -F: '/^CPU\(s\):|^Model name:|^Hypervisor vendor:/ {print}'
        free -m
        "$pg/postgres" --version
        "$bin/vegeta" -version
        printf 'workers=%s read_duration=%s write_rate=%s\n' "$workers" "$seconds" "$write_rate"
        cat /sys/fs/cgroup"$(awk -F: '$1 == 0 {print $3}' /proc/self/cgroup)"/{cpu.max,memory.max} 2>/dev/null || true
    } > environment.txt
    start_messenger baseline
    python3 "$here/workload.py" setup "$auth" "$messenger" "$messenger" > session.json
    python3 "$here/workload.py" targets session.json "$count" | \
        attack -rate="$write_rate" -duration=0 -lazy -format=json > create.bin
fi
if [[ "$phase" == all || "$phase" == baseline || "$phase" == baseline-read ]]; then
    if [[ "$phase" == baseline-read ]]; then
        start_messenger baseline
    fi
    if [[ -f create.bin ]]; then
        report create 201 "$count"
    else
        jq -e --argjson count "$count" '.requests == $count and .status_codes == {"201": $count}' create.json >/dev/null
    fi
    db messenger -c 'VACUUM (ANALYZE)' >/dev/null
    db messenger --csv -c "SELECT chat_id, count(*) AS messages, count(DISTINCT content) AS unique_contents FROM message GROUP BY chat_id" > dataset.csv
    [[ $(db messenger -Atc 'SELECT count(*) FROM message') == "$count" ]]
    read_history baseline
    stop_messenger
fi
if [[ "$phase" == all || "$phase" == iteration1 ]]; then
    start_messenger iteration1
    read_history iteration1
    stop_messenger
fi
if [[ "$phase" == all || "$phase" == optimized ]]; then
    start_messenger optimized
    read_history optimized
fi
