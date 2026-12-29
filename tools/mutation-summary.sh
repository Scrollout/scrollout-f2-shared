#!/usr/bin/env bash
# Prints a summary in Markdown from the output of the mutation check: tools/mutation-summary.sh <title> <log file> [<folder of the module>]
# On GitHub, each place is a link to its line.
set -euo pipefail

link=""
if [[ -n ${GITHUB_REPOSITORY:-} ]]; then link="${GITHUB_SERVER_URL:?}/${GITHUB_REPOSITORY}/blob/${GITHUB_SHA:?}/${3:+$3/}"; fi

awk -v title="$1" -v link="${link}" '
  function row(kind,    at, place, part) {
    at = match($0, / at [^ ]+:[0-9]+:[0-9]+/)
    if (!at) return
    place = substr($0, RSTART + 4, RLENGTH - 4)
    split(place, part, ":")
    place = part[1] ":" part[2]
    if (link != "") place = "[" place "](" link part[1] "#L" part[2] ")"
    return "| " place " | " (kind in meaning ? meaning[kind] : kind) " |\n"
  }
  function kind_in_line() { return match($0, /[A-Z]+_[A-Z_]+/) ? substr($0, RSTART, RLENGTH) : "" }

  BEGIN {
    meaning["CONDITIONALS_NEGATION"] = "The opposite condition, e.g. `==` → `!=`"
    meaning["CONDITIONALS_BOUNDARY"] = "The limit itself, e.g. `<` → `<=`"
    meaning["INVERT_LOGICAL"] = "`&&` ↔ `\\|\\|`"
  }
  /^ *(LIVED|NOT COVERED) / { sub(/^ *(LIVED|NOT COVERED) /, ""); missed++; rows = rows row(kind_in_line()); next }
  /^ *(RUN )?TIMED OUT / { endless++; next }
  /^Killed: / { killed = $2 + 0; finished = 1 }
  /^Test efficacy: / { efficacy = $3 }
  /^ERROR|below .*threshold/ { faults = faults $0 "\n" }

  END {
    passed = finished && faults == ""
    print "## " (passed ? "✅ " : "❌ ") title "\n"
    if (!finished) print "The check stopped before its end. See the log of the job."
    else if (!killed && !missed && !endless) print "No condition changed, so there was nothing to check."
    else {
      print "The check changes one condition of the code at a time. Then a test must fail.\n"
      print "| Result | Changes |\n|---|---|"
      print "| ✅ A test failed | " killed " |"
      if (endless) print "| ✅ The tests did not end | " endless " |"
      print "| " (missed ? "⚠️" : "✅") " No test noticed it | " missed + 0 " |"
      print "\nNoticed: **" efficacy "**. The limit is 80 %."
    }
    if (rows != "") printf "\n### No test noticed these changes\n\n| Place | Change |\n|---|---|\n%s", rows
    if (faults != "") printf "\n```text\n%s```\n", faults
  }' "$2"
