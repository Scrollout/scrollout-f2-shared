# Default values of a variable. Without ":", the rule is the same.
# Complexity 1 of <main>: there is no decision.
set -u

# Complexity 3: :- and - with a value.
use_other_value() {
  echo "${1:-other} ${2-other}"
}

# Complexity 3: := and = with a value.
set_other_value() {
  echo "${size:=10} ${color=red}"
}

# Complexity 3: :+ and + with a value.
use_value_if_set() {
  echo "${1:+first} ${2+second}"
}

# Complexity 3: :? and ? with a text.
stop_if_absent() {
  echo "${1:?no first argument} ${2?no second argument}"
}

# Complexity 3: :? and ? without a text also count, because they can end the script.
stop_without_text() {
  echo "${1:?} ${2?}"
}

# Complexity 1: an empty value leaves out nothing.
empty_values() {
  echo "${1:-} ${2-} ${size:=} ${color=} ${1:+} ${2+}"
}

# Complexity 3: a default value inside a default value.
nested_values() {
  echo "${1:-${2:-none}}"
}

# Complexity 3: :- and the && inside the command of its value.
value_from_command() {
  echo "${1:-$(cd /tmp && pwd)}"
}

# Complexity 1: these forms change the text of a value, and decide nothing.
other_forms() {
  local text=$1
  echo "${#text} ${text#a} ${text##*/} ${text%b} ${text%%.*} ${text/a/b} ${text:1:2} ${text^^} ${!text}"
}

# Complexity 2: :- in the text of a here-document. The word "if" there is only text.
in_text() {
  cat <<TEXT
if ${1:-nobody} && you
TEXT
}

# Complexity 3: if, :-.
in_condition() {
  if [[ ${1:-no} == yes ]]; then echo "yes"; fi
}
