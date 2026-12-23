#!/usr/bin/env bash
set -euo pipefail
umask 077

cd "$(dirname "$0")/.."
cert_dir=${1:-.dev-certs}
mkdir -p "$cert_dir"
work_dir=$(mktemp -d)
trap 'rm -rf -- "$work_dir"' EXIT

for service in auth messenger media gateway; do
  if [[ -e "$cert_dir/$service" ]]; then
    printf 'Certificate directory already exists: %s\n' "$cert_dir/$service" >&2
    exit 1
  fi
done

openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -noenc \
  -keyout "$work_dir/ca.key" -out "$work_dir/ca.crt" -days 365 -subj '/CN=Svyaz local development CA' \
  -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,keyCertSign,cRLSign'

for service in auth messenger media gateway; do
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

for service in auth messenger media gateway; do
  mv -- "$work_dir/$service" "$cert_dir/$service"
done
