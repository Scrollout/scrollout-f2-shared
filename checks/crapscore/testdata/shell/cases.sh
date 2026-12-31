# Multiway decisions: n outcomes add n - 1. This file has only functions, so the module <main> does not exist.

# Complexity 3: two branches and the implicit default have 3 outcomes.
without_default() {
  case "$1" in
    start) echo "starts" ;;
    stop) echo "stops" ;;
  esac
}

# Complexity 3: two branches and the written default have 3 outcomes.
with_default() {
  case "$1" in
    start) echo "starts" ;;
    stop) echo "stops" ;;
    *) echo "unknown" ;;
  esac
}

# Complexity 2: several patterns of one branch are one outcome. The default is the second one.
several_patterns() {
  case "$1" in
    a | b | c) echo "letter" ;;
    *) echo "other" ;;
  esac
}

# Complexity 1: only the default, so there is one outcome.
only_default() {
  case "$1" in
    *) echo "always" ;;
  esac
}

# Complexity 3: a star with quotes, or with other text, is not the default. So the implicit default counts.
star_is_no_default() {
  case "$1" in
    '*') echo "star" ;;
    "--"*) echo "option" ;;
  esac
}

# Complexity 6: 4 outcomes of the outer decision add 3. Inside its branches: if, and 2 outcomes that add 1.
nested() {
  case "$1" in
    one) if [ "$2" = "x" ]; then echo "x"; fi ;;
    two)
      case "$2" in
        y) echo "y" ;;
      esac
      ;;
    three) echo "three" ;;
    *) echo "other" ;;
  esac
}
