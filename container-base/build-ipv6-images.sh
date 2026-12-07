#!/usr/bin/env bash
# Build separately tagged images; does not replace current running experiments.
set -euo pipefail
cd "$(dirname "$0")"
for role in satellite-router ground-station; do
  base=realssd/$role:scale-optimized-20261121
  if [[ $role == satellite-router ]]; then base=realssd/$role:scale-controlfix-20261121; fi
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  (cd "$role/daemon" && GOMAXPROCS=2 go build -o "$work/entrypoint" .)
  printf 'FROM %s\nCOPY entrypoint /Workspace/entrypoint\n' "$base" > "$work/Dockerfile"
  if [[ $role == satellite-router ]]; then
    cp "$role/materials/daemons" "$work/"
    printf 'COPY daemons /etc/frr/daemons\n' >> "$work/Dockerfile"
  fi
  docker build --pull=false -t "realssd/$role:ipv6-20261207" "$work"
  rm -rf "$work"
  trap - EXIT
done
