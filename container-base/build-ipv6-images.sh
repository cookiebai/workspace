#!/usr/bin/env bash
# Build IPv6/IS-IS images; never retag existing running experiments.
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
    printf 'COPY daemons /etc/frr/daemons\nENV OPENSN_ISIS_STAGED_START=0\n' >> "$work/Dockerfile"
  fi
  docker build --pull=false -t "realssd/$role:isis-ipv6-20261207" "$work"
  rm -rf "$work"
  trap - EXIT
done
# Formal startup holds all IS-IS circuits detached until controller activation.
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
printf 'FROM realssd/satellite-router:isis-ipv6-20261207\nENV OPENSN_ISIS_STAGED_START=1\n' > "$work/Dockerfile"
docker build --pull=false -t realssd/satellite-router:isis-ipv6-staged-20261207 "$work"
