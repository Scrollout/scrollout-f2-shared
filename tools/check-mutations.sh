#!/usr/bin/env bash
# Gremlins changes one condition at a time, and the tests must see it. tools/run.sh starts it in the Go container.
set -euo pipefail

(cd checks && mkdir -p /cache/bin && go build -o /cache/bin/ tool)
/cache/bin/gremlins unleash --config tools/mutations.yaml ./... | grep -vE '^ +(KILLED|not caught by)' || exit "${PIPESTATUS[0]}"
