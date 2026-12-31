# Scripts and awk programs inside another file: their names and their lines.
#
# Name:
# - Each such text is one module, "<script N>". N counts the texts of the file from 1, in the order of their first characters.
#   All kinds of text use one count: shell and awk, and each depth. So an outer text has a smaller number than a text inside it.
# - For an awk program, "<script N>" has all its rules together.
# - A function inside a text has its own name, as each function of the file. A name that exists before gets #2.
# - An empty text, and "-" of trap, are not a script and have no number.
# Line:
# - A text in quotes: the line of its opening quote. A text without quotes: the line of the word.
# - A here-document: the first line of its body, also if this is a line with "#!".
# - A function: the line on which its declaration starts.
#
# How to find a text:
# - sh -c: a word of the command is the name of a shell, with or without a folder. A later word is an option that ends with "c".
#   The next word is the text. The command can start with another program, e.g. docker.
# - A here-document for a shell: a word of the command is the name of a shell, and only options follow it.
# - A here-document that starts with "#!" and a shell or awk, for each command.
# - Text in quotes "..." and here-documents without quotes: the values with "$" belong to the outer module.

# Complexity 2 of <main>: if. No decision of a text counts here.
set -eu
if [ -d /work ]; then echo "exists"; fi

# <script 1>, complexity 2: ||.
trap 'rm -r /work || echo "absent"' EXIT
# No script: the empty text ignores the signal, and "-" takes the old action back.
trap '' TERM
trap - INT

# Complexity 1.
ready() {
  echo "ready"
}
# <script 2>, complexity 1: the text is the name of a function.
trap ready USR1

# Complexity 2: && after the command.
text_for_sh() {
  # <script 3>, complexity 4: if, &&, ||.
  sh -c 'if [ -f /a ] && [ -f /b ]; then rm /a || true; fi' && echo "done"
}

# Complexity 1.
text_in_container() {
  # <script 4>, complexity 3: while, ||. Its line is the one of the quote.
  docker exec box /bin/sh -euc '
    while read -r name; do
      cat "$name" || true
    done'
  # <script 5>, complexity 2: for. Other words are between the name of the shell and its options.
  docker run --rm --entrypoint bash example/tools -euo pipefail -c \
    'for name in "$@"; do echo "$name"; done' names one two
}

# Complexity 2: :- in the quotes "...", because the outer shell reads it.
text_with_values() {
  # <script 6>, complexity 3: if, :-. The outer shell does not read the parts with a backslash.
  bash -c "
    if [ -d ${1:-/tmp} ]; then
      echo \"\${HOME:-none}\"
    fi"
}

# Complexity 1: a file of a shell is not a text, so its here-document is only data.
no_text() {
  bash ./plain.sh first <<'DATA'
if a && b; then c; fi
DATA
  grep -c "sh" ./plain.sh
}

# Complexity 2: ||.
here_document_for_shell() {
  # <script 7>, complexity 3: &&, if. Its line is the next one.
  env NAME=one sh 2>&1 <<'COMMANDS' || echo "failed"
    set -eu
    # <script 8>, complexity 2: ||.
    trap 'rm -r /tmp/work || true' EXIT
    cd /tmp && mkdir work
    # Complexity 2: &&. Its name is ready#2.
    ready() { [ -d work ] && echo "ready"; }
    if ready; then
      # <script 9>, complexity 3: the pattern, and && inside it.
      awk '$1 != "" && NF > 1 { print $1 }' list
    fi
COMMANDS
}

# Complexity 2: :- in the here-document without quotes.
here_document_with_values() {
  # <script 10>, complexity 2: &&.
  bash -s <<COMMANDS
cd ${1:-/tmp} && echo "\$PWD"
COMMANDS
}

# Complexity 1.
write_programs() {
  # <script 11>, complexity 5: 3 branches and the default add 3, :-.
  cat >"$1/program" <<'PROGRAM'
#!/usr/bin/env bash
# <script 12>, complexity 1.
trap 'rm -f /tmp/program' EXIT
case "${1:-help}" in
  start) echo "starts" ;;
  stop) echo "stops" ;;
  help) echo "helps" ;;
  *) exit 1 ;;
esac
PROGRAM
  # <script 13>, complexity 2: if. "<<-" takes the tabs away.
  cat >"$1/other" <<-'PROGRAM'
	#!/bin/sh
	if [ -f /a ]; then echo "a"; fi
	PROGRAM
  # <script 14>, complexity 2: the pattern.
  cat >"$1/filter" <<'PROGRAM'
#!/usr/bin/awk -f
# Complexity 2: ?:.
function sign(number) { return number < 0 ? "-" : "+" }
$1 != "" { print sign($1) }
PROGRAM
}
