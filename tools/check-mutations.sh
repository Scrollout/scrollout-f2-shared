#!/usr/bin/env bash
# Gremlins changes one condition at a time, and the tests must see it. tools/run.sh starts it in the Go container.
set -euo pipefail

(cd checks && mkdir -p /cache/bin && go build -o /cache/bin/ tool)
# The progress goes the same way as the results. Otherwise, it can start in the middle of their lines.
/cache/bin/gremlins unleash --config tools/mutations.yaml ./... 2>&1 | grep -vE '^ +(KILLED|not caught by)' || exit "${PIPESTATUS[0]}"
