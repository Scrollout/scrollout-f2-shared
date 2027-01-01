#!/usr/bin/env bash
# Fails if the tests run less than 90% of the code: tools/check-coverage.sh <share>, e.g. 93.4%
# Statements or lines that no test runs can hide a defect. Add tests, never lower the limit.
set -euo pipefail

limit=90
share=${1%\%}
if [[ ! ${share} =~ ^[0-9]+(\.[0-9]+)?$ ]]; then
  echo "\"$1\" is not a share of the code" >&2
  exit 1
fi
if awk -v share="${share}" -v limit="${limit}" 'BEGIN { exit !(share < limit) }'; then
  echo "The tests run ${share}% of the code, and the limit is ${limit}%: add tests, never lower the limit." >&2
  exit 1
fi
