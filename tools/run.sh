#!/usr/bin/env bash
# Runs a script in the Go container, with a PostgreSQL for the time of the script: tools/run.sh <script>
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
name="f2-shared-$$"
user=$(id -u)
group=$(id -g)

cleanup() {
  docker rm -fv "${name}" >/dev/null 2>&1 || true
  docker network rm "${name}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

mkdir -p "${root}/.cache/go"
docker network create "${name}" >/dev/null
# Only this network reaches the server, and it has no data. So it needs no password.
# The mutation check runs the tests several times at the same moment.
docker run -d --name "${name}" --network "${name}" --tmpfs /var/lib/postgresql \
  -v "${root}/tools/roles.sql:/docker-entrypoint-initdb.d/roles.sql:ro" \
  -e POSTGRES_HOST_AUTH_METHOD=trust "${POSTGRES_IMAGE:?}" -c max_connections=1000 >/dev/null
# The test server of the image listens on TCP only after its setup.
timeout 60 bash -c "until docker exec ${name} pg_isready -q -h 127.0.0.1; do sleep 0.2; done"
docker run --rm -u "${user}:${group}" --network "${name}" -v "${root}:/shared" -v "${root}/.cache/go:/cache" -w /shared \
  -e HOME=/cache -e GOPATH=/cache/gopath -e GOCACHE=/cache/build -e GOLANGCI_LINT_CACHE=/cache/lint -e GOFLAGS=-modcacherw \
  -e "F2_TEST_POSTGRES=postgres://postgres@${name}:5432/postgres?sslmode=disable" "${GO_IMAGE:?}" bash "/shared/$1"
