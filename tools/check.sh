#!/usr/bin/env bash
# All checks of the Go code. tools/run.sh starts it in the Go container.
set -euo pipefail

step() { echo "== $*"; }

step "checks: go.mod, golangci-lint, tests, build, ignored values, assertions and govulncheck"
cd checks
go mod tidy -diff
golangci-lint run ./...
mkdir -p /cache/bin /cache/coverage
go test -coverpkg=./... -coverprofile=/cache/coverage/checks.out ./...
checks_table=$(go tool cover -func=/cache/coverage/checks.out)
go build -o /cache/bin/ tool
go vet -vettool=/cache/bin/ignoredvalues ./...
/cache/bin/assertions ../tools/limits.tsv .
/cache/bin/govulncheck ./...
cd ..

step "SQL text is only in .sql files"
# All files, except the .sql files and the examples of the check itself.
find . -type f -not -name '*.sql' -not -path './.git' -not -path './.git/*' -not -path './.cache/*' -not -path './checks/sqltext/testdata/*' | /cache/bin/sqltext

step "each link is public"
# All files, except the examples of the check itself.
find . -type f -not -path './.git' -not -path './.git/*' -not -path './.cache/*' -not -path './checks/privatelinks/main_test.go' | \
  /cache/bin/privatelinks Scrollout/scrollout-f2-gateway Scrollout/scrollout-f2-shared

step "go.mod is complete"
go mod tidy -diff

# The tests run at the same time as the other checks. Their output comes at the end.
tests=$(mktemp)
go test -race -count=1 -coverpkg=./... -coverprofile=/cache/coverage/shared.out ./... >"${tests}" 2>&1 &
run=$!

step "golangci-lint"
golangci-lint run ./...

step "each ignored value has _ ="
go vet -vettool=/cache/bin/ignoredvalues ./...

step "assertions: the average for each function, and each one"
/cache/bin/assertions tools/limits.tsv .

step "govulncheck"
/cache/bin/govulncheck ./...

step "tests"
result=0
wait "${run}" || result=$?
cat "${tests}"
((result == 0)) || exit "${result}"

# The share of the statements that the tests run. The mutation check says if the tests also see a fault.
table=$(go tool cover -func=/cache/coverage/shared.out)
step "coverage: shared code: ${table##*[[:space:]]} of the statements of Go"
step "coverage: checks: ${checks_table##*[[:space:]]} of the statements of Go"

step "the coverage reaches its limit"
for share in "${table##*[[:space:]]}" "${checks_table##*[[:space:]]}"; do tools/check-coverage.sh "${share}"; done

step "fuzz test of the trace header"
go test -run '^$' -fuzz '^FuzzParseParent$' -fuzztime 5s ./platform
