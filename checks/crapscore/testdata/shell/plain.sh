# Constructs that change the order of the work, but decide nothing. The decisions inside them belong to the surrounding module.
# Complexity 1 of <main>.
set -euo pipefail
exec 3>&1

# Complexity 1: |, |&, &, and !.
add_nothing() {
  sort "$1" | uniq
  sort "$1" |& uniq
  sleep 1 &
  wait
  ! grep -q "x" "$1"
}

# Complexity 1: coproc, with and without a name.
background_program() {
  coproc cat
  coproc FILTER { cat; }
  wait
}

# Complexity 1: ( ), { }, $( ), its old form, <( ), and >( ).
groups() {
  (cd /tmp)
  { echo "one"; }
  echo "$(date) `date`"
  diff <(sort "$1") <(sort "$2")
  sort "$1" > >(uniq)
}

# Complexity 9: && in ( ), || in { }, && in $( ), || in the old form, && in <( ), || in >( ), && after !, if in coproc.
decisions_inside() {
  (cd /tmp && pwd)
  { rm old || echo "absent"; }
  echo "$(cd /tmp && pwd) `rm old || pwd`"
  sort <(cd /tmp && ls) > >(uniq || cat)
  ! grep -q "x" "$1" && echo "no x"
  coproc { if read -r line; then echo "$line"; fi; }
}

# Complexity 4: while in a pipe, if in a pipe, && in a part with &.
decisions_in_pipes() {
  sort "$1" | while read -r line; do echo "$line"; done
  sort "$1" | if read -r line; then echo "$line"; fi
  sleep 1 && echo "late" &
}

# Complexity 1: return and exit.
leave() {
  (exit 3)
  return 0
}

# Complexity 1: a here-document and a here-string for another program are data, also with words of the shell in them.
data() {
  cat <<'TEXT'
if a && b; then c || d; fi
TEXT
  cat <<<"a && b"
}
