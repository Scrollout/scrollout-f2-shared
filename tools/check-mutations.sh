#!/usr/bin/env bash
# Gremlins changes one condition at a time, and the tests must see it. tools/run.sh starts it in the Go container.
set -euo pipefail

(cd checks && mkdir -p /cache/bin && go build -o /cache/bin/ tool)
# The progress goes the same way as the results. Otherwise, it can start in the middle of their lines.
log=$(mktemp)
status=0
/cache/bin/gremlins unleash --config tools/mutations.yaml ./... 2>&1 | tee "${log}" | grep -vE '^ +(KILLED|not caught by)' || status=${PIPESTATUS[0]}
if ((status != 0)); then exit "${status}"; fi
# After such a line, Gremlins goes on and ends with a good result. But a test did not run as it does normally.
if grep -q '^ERROR' "${log}"; then
  echo "Gremlins reports an error, see the lines with ERROR." >&2
  exit 1
fi
