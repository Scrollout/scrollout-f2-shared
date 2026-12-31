set -e
# line: 12
# Complexity 2: &&.
show() { [ -f "$1" ] && cat "$1"; }
if [ -f list ]; then
  show list
fi
for name in one two; do echo "$name"; done
