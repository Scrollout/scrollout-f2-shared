#!/usr/bin/env bash
# Calculates the CRAP score of each module of the code. "make check-crap" writes the list of the files and the scripts of the workflows
# into .cache/crap. Then tools/run.sh starts this script in the Go container.
set -euo pipefail

out=.cache/crap

step() { echo "== crap: $*"; }

# test_group <name in crap.yaml> <folder of the Go module>
# A plain "go test" runs only the stored examples of a fuzz test. Tests from the cache of Go would record nothing.
# A group that fails gets no file, so the report names it and fails.
test_group() {
  step "tests of the group $1"
  if CRAP_PATHS="${PWD}/${out}/paths" go -C "${out}/tree/$2" test -count=1 ./...; then
    touch "${out}/passed/$1"
  fi
}

step "copy of the code that records each decision"
# check.sh builds the same program in /cache/bin at the same time.
go -C checks build -o "../${out}/crapscore" ./crapscore
"${out}/crapscore" instrument --config crap.yaml --out "${out}" --scripts "${out}/scripts" \
  --recorder go=checks/crapscore/recorder/recorder.go <"${out}/files.txt"

test_group go-shared .
test_group go-checks checks

# The report writes the first line of this step.
"${out}/crapscore" report --config crap.yaml --in "${out}" --report-only
