#!/bin/bash
# Builds and starts the demo API of a branch, with made-up data.
set -euo pipefail
ref=${1:-dev}; repo=/data/pennywise
[ -d $repo ] || git clone -q https://github.com/Rishabh-Kapri/pennywise.git $repo
cd $repo; git fetch -q origin "$ref"; git checkout -qf FETCH_HEAD; git log --oneline -1
export COMPOSE_PROJECT_NAME=lab
# Android draws on the CPU, so it waits while Go compiles.
docker pause android >/dev/null; trap 'docker unpause android >/dev/null' EXIT
docker compose --env-file /dev/null -f compose.demo.yml up --build -d --wait api > /data/api.log 2>&1 || { tail -20 /data/api.log; exit 1; }
/lab/api-link.sh; echo "api ready"
