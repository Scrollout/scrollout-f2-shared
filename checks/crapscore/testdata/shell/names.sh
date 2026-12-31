# Names of functions. This file has only functions, so the module <main> does not exist.
# A function has its own name, also inside another function. Each further module with this name gets #2, #3 in the order of the lines.

# Complexity 1.
first() {
  echo "first"
}

# Complexity 1: the "if" inside "inner" belongs to "inner".
outer() {
  # Complexity 2: if.
  inner() {
    if [ -f "$1" ]; then echo "file"; fi
  }
  inner "$1"
}

# Complexity 2: if. The declarations inside it add 0.
choose() {
  if [ -f "$1" ]; then
    # Complexity 1.
    show() { cat "$1"; }
  else
    # Complexity 2: ||. Its name is show#2.
    show() { ls "$1" || true; }
  fi
}

# Complexity 2: &&. Other forms of a declaration.
function second {
  cd /tmp && pwd
}

# Complexity 1: the body is a subshell.
third() (
  cd /tmp
)

# Complexity 2: if. Its name is first#2.
first() {
  if [ -f "$1" ]; then echo "again"; fi
}

# Complexity 3: for, ||. The body is a loop.
fourth() for file in *.txt; do rm "$file" || true; done
