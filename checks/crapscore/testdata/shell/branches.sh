# Conditions and branches.
# Each comment "Complexity <n>" gives the calculation of the next module: 1, plus each decision.
# "<main>" has the line 1 in each file. A function has the line on which its declaration starts.
# Complexity 1 of <main>: "set" and the calls of functions decide nothing.
set -eu

# Complexity 1: no decision.
straight() {
  echo "one"
  echo "two"
}

# Complexity 2: if.
one_branch() {
  if [ -f "$1" ]; then
    echo "file"
  fi
}

# Complexity 4: if, elif, elif. "else" adds 0.
several_branches() {
  if [ -f "$1" ]; then
    echo "file"
  elif [ -d "$1" ]; then
    echo "folder"
  elif [ -L "$1" ]; then
    echo "link"
  else
    echo "nothing"
  fi
}

# Complexity 3: && and ||, also outside a condition.
list() {
  mkdir -p "$1" && cd "$1"
  rm -f old || echo "no old file"
}

# Complexity 4: if, &&, ||.
condition_with_parts() {
  if [ -f "$1" ] && [ -r "$1" ] || [ -d "$1" ]; then echo "readable"; fi
}

# Complexity 6: if, && and || inside [[ ]], && after it, || inside (( )).
bash_conditions() {
  if [[ -f $1 && (-r $1 || -w $1) ]] && (($# > 1 || $# == 0)); then
    echo "yes"
  fi
}

# Complexity 5: ?: inside (( )), then ?:, && and || inside $(( )).
arithmetic() {
  local size=$1 result
  ((result = size > 9 ? 9 : size))
  echo "$((result > 5 ? 5 : result)) $((size > 1 && size < 9 || size == 100))"
}

straight
one_branch "$0"
