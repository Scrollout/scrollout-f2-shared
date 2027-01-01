#!/usr/bin/env bash
# Prints a summary in Markdown from the output of "make check": tools/check-summary.sh <log file>
# Each step prints a line "== <step>". A target ends at its first step that fails, and make then names the target.
set -euo pipefail

sed 's/\x1b\[[0-9;]*m//g' "$1" | awk '
  function result_of(i) {
    if (i in failed) return "❌ failed"
    if (!complete && !failures && i == steps) return "❔ not finished"
    return "✅ passed"
  }
  # A line "== coverage: <module>: <share> of the <unit>" is a row of this table, not a step.
  function print_coverage(    i) {
    if (!modules) return
    print "\n### Coverage of the fast tests\n\n| Module | Share | Of |\n|---|---:|---|"
    for (i = 1; i <= modules; i++) print coverage[i]
  }
  # At most the last 60 lines.
  function print_output(i,    count, lines, j) {
    count = split(output[i], lines, "\n")
    print "\n### " names[i] "\n\n``````text"
    for (j = (count > 60 ? count - 60 : 1); j <= count; j++) if (lines[j] != "") print lines[j]
    print "``````"
  }

  /^== coverage: / {
    share = $0
    sub(/^== coverage: [^:]*: /, "", share)
    name = substr($0, 14)
    sub(/: .*/, "", name)
    of = share
    sub(/ .*/, "", share)
    sub(/^[^ ]* of the /, "", of)
    coverage[++modules] = "| **" name "** | " share " | " of " |"
    next
  }
  /^== / { names[++steps] = substr($0, 4); part = steps; next }
  function target_of(step) { return step == "ShellCheck" || step == "SQLFluff" ? step : "Go" }
  /^make(\[[0-9]+\])?: \*\*\* \[.*: check-(go|shell|sql)\] Error/ {
    target = /check-shell/ ? "ShellCheck" : /check-sql/ ? "SQLFluff" : "Go"
    # Without a step of this target, the start of its container failed.
    if (!steps || target_of(names[steps]) != target) {
      names[++steps] = target ": start of the container"
      output[steps] = output[part]
    }
    failed[steps] = 1
    failures++
    # The next lines belong to another target.
    part = "other"
    output[part] = ""
    next
  }
  /^All checks passed\.$/ { complete = 1 }
  { output[part] = output[part] $0 "\n" }

  END {
    print (complete ? "## ✅ All checks passed" : "## ❌ The checks failed") "\n"
    print "| Step | Result |\n|---|---|"
    for (i = 1; i <= steps; i++) print "| " names[i] " | " result_of(i) " |"
    print_coverage()
    if (!complete && !failures) print "\nThe run stopped before its end. See the log of the job."
    for (i = 1; i <= steps; i++) if (i in failed) print_output(i)
  }'
