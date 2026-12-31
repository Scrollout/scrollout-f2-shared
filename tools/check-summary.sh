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
  # At most the last 60 lines. The scores have one line for each module above the limit and for each deviation, so all of them stay.
  function print_output(i,    count, lines, j) {
    count = split(output[i], lines, "\n")
    print "\n### " names[i] "\n\n``````text"
    for (j = (count > 60 && !is_scores(i) ? count - 60 : 1); j <= count; j++) if (lines[j] != "") print lines[j]
    print "``````"
  }

  function is_scores(i) { return names[i] == "crap: scores" }
  # The tests of a group can fail before the report names the group. The step of these tests then has the reason.
  function fail_group(line,    i) {
    sub(/^test group /, "", line)
    sub(/: it failed or did not end$/, "", line)
    for (i = 1; i <= steps; i++) if (names[i] == "crap: tests of the group " line) failed[i] = 1
  }

  /^== / { names[++steps] = substr($0, 4); part = steps; next }
  function target_of(step) { return step == "ShellCheck" || step == "SQLFluff" ? step : step ~ /^crap: / ? "crap" : "Go" }
  /^make(\[[0-9]+\])?: \*\*\* \[.*: check-(go|crap|shell|sql)\] Error/ {
    target = /check-shell/ ? "ShellCheck" : /check-sql/ ? "SQLFluff" : /check-crap/ ? "crap" : "Go"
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
  /^test group .*: it failed or did not end$/ { fail_group($0) }
  { output[part] = output[part] $0 "\n" }
  # The last line of the scores. The next lines belong to another target.
  /^[0-9]+ modules, [0-9]+ above the limit, |^No score is reported, / { part = "other" }

  END {
    print (complete ? "## ✅ All checks passed" : "## ❌ The checks failed") "\n"
    print "| Step | Result |\n|---|---|"
    for (i = 1; i <= steps; i++) print "| " names[i] " | " result_of(i) " |"
    if (!complete && !failures) print "\nThe run stopped before its end. See the log of the job."
    for (i = 1; i <= steps; i++) if (i in failed || is_scores(i)) print_output(i)
  }'
