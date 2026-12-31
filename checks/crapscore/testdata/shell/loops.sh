# Loops.
# Complexity 3 of <main>: for, while.
for name in one two; do echo "$name"; done
while read -r line; do echo "$line"; done <"$0"

# Complexity 2: a loop over a list.
over_list() {
  for file in *.txt; do echo "$file"; done
}

# Complexity 2: a loop over the arguments, without a written list.
over_arguments() {
  for argument; do echo "$argument"; done
}

# Complexity 2: until.
wait_for_file() {
  until [ -f "$1" ]; do sleep 1; done
}

# Complexity 3: while with a constant condition, if. "break" adds 0.
endless() {
  while true; do
    if [ -f "$1" ]; then break; fi
  done
}

# Complexity 2: a loop of bash with a written condition.
count_up() {
  for ((i = 0; i < 3; i++)); do echo "$i"; done
}

# Complexity 3: a loop of bash with a written condition, and && inside it.
count_with_two_limits() {
  for ((i = 0; i < 3 && i < $1; i++)); do echo "$i"; done
}

# Complexity 2: a loop without a written condition adds 0. The "if" adds 1.
without_condition() {
  for (( ; ; )); do
    if [ -f "$1" ]; then return; fi
  done
}

# Complexity 5: for, while, &&, if. "continue" adds 0.
nested_loops() {
  for folder in "$@"; do
    while [ -d "$folder" ] && read -r answer; do
      if [ "$answer" = "next" ]; then continue 2; fi
      rmdir "$folder"
    done
  done
}
