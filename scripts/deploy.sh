#!/usr/bin/env bash
set -euo pipefail
umask 077
head=$(gh api "repos/$GITHUB_REPOSITORY/git/ref/heads/dev" --jq .object.sha)
if [[ "$head" != "$GITHUB_SHA" ]]; then
  echo "Skipping obsolete commit $GITHUB_SHA (dev is $head)"
  exit 0
fi
tmp=$(mktemp -d)
trap 'rm -r -- "$tmp"' EXIT
printf '%s\n' "${VM_SSH_KEY:?}" > "$tmp/key"
printf '%s\n' "${VM_KNOWN_HOSTS:?}" > "$tmp/known_hosts"
digest=$(sha256sum release.tar | cut -d' ' -f1)
side=backend
# GitHub signs the artifact digest together with the repository, ref and workflow.
token=$(curl -fsS --max-time 20 -H "Authorization: bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" \
  "${ACTIONS_ID_TOKEN_REQUEST_URL}&audience=se7en-$side-$digest" | jq -er .value)
{
  printf '%s %s\n' "$digest" "$token"
  cat release.tar
} | ssh -T -F /dev/null -o BatchMode=yes -o IdentitiesOnly=yes -o ConnectTimeout=20 \
      -o StrictHostKeyChecking=yes -o "UserKnownHostsFile=$tmp/known_hosts" \
      -i "$tmp/key" -- "ubuntu@${VM_HOST:?}" "deploy-$side"
