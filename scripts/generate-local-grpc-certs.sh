#!/usr/bin/env bash
set -euo pipefail
umask 077

cd "$(dirname "$0")/.."
cert_dir=${1:-.dev-certs}
mkdir -p "$cert_dir"

services=()
missing_grpc=0
for service in auth messenger media gateway; do
  dir="$cert_dir/$service"
  if [[ -s "$dir/ca.crt" && -s "$dir/tls.crt" && -s "$dir/tls.key" ]]; then
    continue
  fi
  if [[ -e "$dir" && ( ! -d "$dir" || -n "$(find "$dir" -mindepth 1 -print -quit)" ) ]]; then
    printf 'Incomplete certificate directory: %s\n' "$dir" >&2
    exit 1
  fi
  services+=("$service")
  if [[ "$service" != gateway ]]; then
    ((missing_grpc += 1))
  fi
done

if (( ${#services[@]} == 0 )); then
  exit 0
fi
if (( missing_grpc > 0 && missing_grpc < 3 )); then
  printf 'Restore the missing gRPC certificates. All three services must share one CA.\n' >&2
  exit 1
fi

work_dir=$(mktemp -d "$cert_dir/.tmp.XXXXXXXX")
trap 'rm -rf -- "$work_dir"' EXIT

openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -noenc \
  -keyout "$work_dir/ca.key" -out "$work_dir/ca.crt" -days 365 -subj '/CN=Svyaz local development CA' \
  -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,keyCertSign,cRLSign'

for service in "${services[@]}"; do
  mkdir "$work_dir/$service"
  openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -noenc \
    -keyout "$work_dir/$service/tls.key" -out "$work_dir/$service.csr" -subj "/CN=$service.internal"
  if [[ "$service" == gateway ]]; then
    san='subjectAltName=DNS:localhost,IP:127.0.0.1'
    usage='extendedKeyUsage=serverAuth'
  else
    san="subjectAltName=DNS:$service.internal"
    usage='extendedKeyUsage=serverAuth,clientAuth'
  fi
  printf '%s\n' "$san" "$usage" \
    "keyUsage=critical,digitalSignature" > "$work_dir/$service.ext"
  openssl x509 -req -in "$work_dir/$service.csr" -CA "$work_dir/ca.crt" -CAkey "$work_dir/ca.key" \
    -CAcreateserial -out "$work_dir/$service/tls.crt" -days 365 -extfile "$work_dir/$service.ext"
  cp "$work_dir/ca.crt" "$work_dir/$service/ca.crt"
done

for service in "${services[@]}"; do
  mv -T -- "$work_dir/$service" "$cert_dir/$service"
done
