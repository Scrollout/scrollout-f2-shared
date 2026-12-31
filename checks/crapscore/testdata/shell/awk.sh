# Programs for awk. "embedded.sh" has the rules for the names and the lines.
# Each pattern of a rule is a decision, but not BEGIN and END. "next", "nextfile", and "exit" add 0, as "continue" and "return".
# Complexity 1 of <main>.
set -eu

# Complexity 1: the decisions of the program belong to its own modules.
with_functions() {
  # <script 1>, complexity 6: the pattern /^#/, the pattern with ==, || inside it, ?: in the third rule, if in END.
  sort "$1" | awk -v limit=3 '
    # Complexity 2: ?:.
    function larger(a, b) { return a > b ? a : b }
    # Complexity 4: for, if, &&. "&&" inside a string is text.
    function count(text,    parts, number, i, total) {
      number = split(text, parts, "&&")
      for (i = 1; i <= number; i++)
        if (parts[i] != "" && parts[i] != "-") total++
      return total
    }

    BEGIN { FS = ":" }
    /^#/ { next }
    $1 == "total" || NR > limit { print count($2) }
    { widest = larger(widest, NF); kind = (NF ? "text" : "empty") }
    # Complexity 1. A function can stand between two rules.
    function show(value) { print "Widest: " value }
    END {
      if (widest) show(widest)
      else print kind
    }'
}

# Complexity 1.
loops() {
  # <script 2>, complexity 8: while, if, do, for with "in", && in the condition of the third "for", for, while with getline.
  awk 'BEGIN {
    while (i < 3) { i++; if (i == 2) continue }
    do { i-- } while (i > 0)
    for (name in ENVIRON) print name
    for (i = 0; i < 3 && !found; i++) found = i
    for (;;) break
    while ((getline line < "list") > 0) print line
    exit
  }'
}

# Complexity 1.
patterns() {
  # <script 3>, complexity 6: a pattern without an action, 2 patterns of a range, a pattern with "!", a pattern with a number.
  awk '
    /a|b/
    /begin/, /end/ { print "inside" }
    !($1 in seen) { seen[$1] = 1; nextfile }
    1 { print }
  ' "$1"
}

# Complexity 2: || in the pipe.
short_programs() {
  # <script 4>, complexity 1: a rule without a pattern. <script 5>, complexity 2: the pattern.
  awk '{ print $1 }' "$1" |
    FIELDS=2 awk -F: '$1 ~ ENVIRON["FIELDS"] { print $2 }' || true
}

# Complexity 1.
same_name() {
  # <script 6>, complexity 1. The name of its function is larger#2.
  awk '
    # Complexity 2: if.
    function larger(a, b) {
      if (a > b) return a
      return b
    }
    { print larger($1, $2) }' "$1"
}

# Complexity 1: "-f" names a file, so there is no text.
from_file() {
  awk -f program.awk "$1"
}
