#!/usr/bin/env bash
# Run as root on the existing systemd host. Keep DB, uploads, TLS and dotenv paths intact.
set -Eeuo pipefail
release=${1:?}
sha=${2:?}
run=${3:?}
exec 9>/run/lock/se7en-deploy.lock
flock -w 480 9
state=/opt/se7en/backend.run
if [[ -f $state ]] && (( run <= $(cat "$state") )); then echo 'Already superseded'; exit 0; fi
services=(media auth messenger)
ports=(8030 8010 8020)
command -v ffmpeg >/dev/null
test -x "$release/bin/migrate"
backup=$(mktemp -d /var/backups/se7en/ci-backend-XXXXXXXX)
dropin() { echo "/etc/systemd/system/se7en-$1.service.d/99-ci.conf"; }
for name in "${services[@]}"; do
  test -x "$release/bin/$name"
  systemctl is-active --quiet "se7en-$name"
  path=$(dropin "$name")
  test -d "${path%/*}"
  if [[ -f $path ]]; then cp "$path" "$backup/$name.conf"; fi
  runuser -u postgres -- pg_dump -Fc -d "$name" > "$backup/$name.dump"
  pg_restore -l "$backup/$name.dump" >/dev/null
done
# Only additive, backwards-compatible SQL is admitted to the forward directory.
# A rollback restores binaries, never a database over newer user data.
for name in "${services[@]}"; do
  systemd-run --quiet --wait --collect --uid=ubuntu -p NoNewPrivileges=yes \
    -p "EnvironmentFile=/home/ubuntu/se7en/deploy/$name.env" "$release/bin/migrate" "$name"
done

healthy() {
  local i pid
  for i in "${!services[@]}"; do
    pid=$(systemctl show "se7en-${services[i]}" -p MainPID --value) || return 1
    if [[ -n ${1:-} ]]; then
      [[ $(readlink "/proc/$pid/exe") == "$1/bin/${services[i]}" ]] || return 1
    fi
    curl -fsS --max-time 2 "http://127.0.0.1:${ports[i]}/health" | grep -Eq '"status":[ ]*"ok"' || return 1
  done
}
restart() {
  systemctl daemon-reload || return 1
  systemctl restart se7en-media se7en-auth se7en-messenger || return 1
  for _ in {1..20}; do
    if healthy "$@"; then sleep 1; healthy "$@" && return 0; fi
    sleep 1
  done
  return 1
}
rollback() {
  trap - ERR HUP INT TERM
  echo "Restoring previous service configuration from $backup" >&2
  for name in "${services[@]}"; do
    path=$(dropin "$name")
    if [[ -f $backup/$name.conf ]]; then
      cp "$backup/$name.conf" "$path"
    else
      rm -f -- "$path"
    fi
  done
  systemctl reset-failed se7en-media se7en-auth se7en-messenger || true
  restart
  exit 1
}
trap rollback ERR HUP INT TERM
for name in "${services[@]}"; do
  path=$(dropin "$name")
  printf '[Service]\nExecStart=\nExecStart=%s/bin/%s\n' "$release" "$name" > "$path.next"
  mv -f "$path.next" "$path"
done
restart "$release"
echo "$run" > "$state.next"
mv -f "$state.next" "$state"
trap - ERR HUP INT TERM
echo "Backend $sha healthy"
