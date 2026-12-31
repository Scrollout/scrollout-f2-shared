# The text for sed, jq, and yq is a filter, and not a module. Its decisions count nowhere.
# Complexity 1 of <main>.
set -eu

# Complexity 1.
with_sed() {
  sed -n '/begin/,/end/ { /x/d; s/a/b/; t; p }' "$1"
  sed -e 's/&&/and/' -e 's/||/or/' "$1"
}

# Complexity 1: no "def" here. ".default" and a string with this word are not a function.
with_jq() {
  jq --raw-output '.default // (if .a and .b then "def f: 1;" else "x" end)' "$1"
}

# Complexity 2: || after the command.
with_yq() {
  yq '.jobs[] | select(.run and .name) | .run // "none"' "$1" || echo "failed"
}
