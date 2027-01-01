#!/usr/bin/env bash
# Prints the CRAP scores in Markdown from the output of "make check": tools/crap-summary.sh <log file>
# On GitHub, each function above the limit gets a link to its line.
set -euo pipefail

files=""
if [[ -n "${GITHUB_SHA:-}" ]]; then files="${GITHUB_SERVER_URL:?}/${GITHUB_REPOSITORY:?}/blob/${GITHUB_SHA}/"; fi

# The coverage of all functions with a measurement: the tested paths and all paths. The report has one line for each function.
paths="0 0"
report=.cache/crap/report.tsv
if [[ -f "${report}" ]]; then
  paths="$(awk -F '\t' '$4 != "not measured" { tested += $3; all += $2 } END { print tested + 0, all + 0 }' "${report}")"
fi

sed 's/\x1b\[[0-9;]*m//g' "$1" | awk -v files="${files}" -v paths="${paths}" '
  # 3322 becomes 3,322.
  function count(number) {
    while (number ~ /[0-9][0-9][0-9][0-9]/) number = with_separator(number)
    return number
  }
  function with_separator(number) {
    match(number, /^[0-9]+/)
    return substr(number, 1, RLENGTH - 3) "," substr(number, RLENGTH - 2)
  }
  function functions(number) { return count(number) (number == 1 ? " function" : " functions") }

  # A text is not Markdown or HTML.
  function plain(text) {
    gsub(/&/, "\\&amp;", text)
    gsub(/</, "\\&lt;", text)
    gsub(/[\\`*_|~\[\]]/, "\\\\&", text)
    return text
  }
  function code(text) {
    gsub(/\|/, "\\|", text)
    return "`" text "`"
  }

  function place_of(file, line) { return files == "" ? code(file ":" line) : "[" file ":" line "](" files file "#L" line ")" }
  function solution_of(text) {
    if (text ~ /^One more /) return "Test 1 more path, or split the function"
    if (text ~ /^[0-9]+ more /) return "Test " (text + 0) " more paths, or split the function"
    return "Split the function"
  }
  # <file>:<line> <name>: score <score>, complexity <complexity>, tested paths <number>. <what to do>
  function read_function(line,    at, place, numbers, rest, cells) {
    at = index(line, ": score ")
    match(line, /:[0-9]+ /)
    place = code(substr(line, RSTART + RLENGTH, at - RSTART - RLENGTH)) "<br>" place_of(substr(line, 1, RSTART - 1), substr(line, RSTART + 1, RLENGTH - 2))
    numbers = substr(line, at + 8)
    match(numbers, /(tested paths [0-9]+|coverage not measured)\. /)
    rest = substr(numbers, RSTART + RLENGTH)
    split(substr(numbers, 1, RSTART + RLENGTH - 3), cells, ", ")
    sub(/^complexity /, "", cells[2])
    sub(/^(tested paths|coverage) /, "", cells[3])
    add_row("| " place " | " cells[1] " | " cells[2] " | " cells[3] " | " coverage_of(cells[3], cells[2]) " | ", rest)
  }
  function percent(part, all) { return sprintf("%.0f %%", 100 * part / all) }
  function coverage_of(tested, complexity) { return tested ~ /^[0-9]+$/ ? percent(tested, complexity) : "-" }
  function add_row(start, rest) {
    if (sub(/^Deviation: /, "", rest)) { accepted = accepted start plain(rest) " |\n"; deviations++ }
    else { above = above start solution_of(rest) " |\n"; risky++ }
  }

  # <name> (<reason>), <name> (<reason>)
  function read_groups(line, counts,    name) {
    while (match(line, /^[^ ,]+/)) {
      name = substr(line, 1, RLENGTH)
      line = substr(line, RLENGTH + 1)
      groups = groups "| " plain(name) " | " counts " | " plain(reason_in(line)) " |\n"
      sub(/^( \([^)]*\))?(, )?/, "", line)
    }
  }
  function reason_in(line) { return match(line, /^ \([^)]*\)/) ? substr(line, 3, RLENGTH - 3) : "" }

  function print_rows(title, last, rows) {
    if (rows != "") print "\n#### " title "\n\n| Function | Score | Complexity | Tested paths | Coverage | " last " |\n|---|---|---|---|---|---|\n" rows
  }
  function heading() {
    if (!modules) return "❌ CRAP score: no result"
    if (risky) return "❌ CRAP score: " functions(risky) " above the limit"
    return faults == "" ? "✅ CRAP score: no function above the limit" : "❌ CRAP score: a deviation is wrong"
  }
  function print_result() {
    print "The score is high if a function has many decisions, and the tests execute only a few of its paths.\n"
    print "| Result | Functions |\n|---|---|"
    print "| ✅ Within the limit of 30 | " count(modules - risky - deviations) " |"
    if (deviations) print "| ⚠️ Above the limit, with an accepted deviation | " count(deviations) " |"
    if (risky) print "| ❌ Above the limit | " count(risky) " |"
    print_coverage()
  }
  function print_coverage(    numbers) {
    split(paths, numbers, " ")
    if (numbers[2] > 0) print "\nCoverage: **" percent(numbers[1], numbers[2]) "**. The tests execute " count(numbers[1]) " of " count(numbers[2]) " basis paths. Code without a measurement, e.g. in shell, does not count."
  }
  function print_details() {
    print "\n<details><summary>Tests that count for the score</summary>\n\n| Tests | Count | Reason |\n|---|---|---|\n" groups "\n</details>"
    if (modules) print "\nThe file `crap-score-of-each-module` of this run has the score of each function."
  }

  /^== / { inside = ($0 == "== crap: scores"); found += inside; next }
  /^make(\[[0-9]+\])?: / { inside = 0 }
  inside { read_line($0) }

  function read_line(line) {
    if (sub(/^Count for the coverage: /, "", line)) { read_groups(line, "✅ Yes"); return }
    if (sub(/^Do not count: /, "", line)) { read_groups(line, "No"); return }
    if (line ~ /^[0-9]+ modules, /) { modules = line + 0; inside = 0; return }
    if (line ~ /: score [0-9.]+, complexity [0-9]+, /) { read_function(line); return }
    faults = faults line "\n"
  }

  function print_all() {
    print "\n### " heading() "\n"
    if (modules) print_result()
    print_rows("❌ Above the limit", "What to do", above)
    print_rows("⚠️ Accepted deviations", "Reason", accepted)
    if (faults != "") print "\n``````text\n" faults "``````"
    print_details()
  }

  END { if (found) print_all() }'
