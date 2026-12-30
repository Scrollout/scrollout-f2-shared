#!/usr/bin/env bash
# Runs a script in the Go container, with a PostgreSQL for the time of the script: tools/run.sh <script>
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
name="f2-shared-$$"
export F2_ROLES="${root}/tools/roles.sql"
compose=(docker compose --progress quiet --project-name "${name}" --file "${root}/tools/postgres.yaml")
user=$(id -u)
group=$(id -g)

trap '"${compose[@]}" down --volumes --timeout 1 >/dev/null 2>&1' EXIT

mkdir -p "${root}/.cache/go"
"${compose[@]}" up --detach --wait --wait-timeout 60 --quiet-pull
docker run --rm -u "${user}:${group}" --network "${name}_default" -v "${root}:/shared" -v "${root}/.cache/go:/cache" -w /shared \
  -e HOME=/cache -e GOPATH=/cache/gopath -e GOCACHE=/cache/build -e GOLANGCI_LINT_CACHE=/cache/lint -e GOFLAGS=-modcacherw \
  -e "F2_TEST_POSTGRES=postgres://postgres@postgresql:5432/postgres?sslmode=disable" "${GO_IMAGE:?}" bash "/shared/$1"
