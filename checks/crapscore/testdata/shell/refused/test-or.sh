# "-o" has no defined order. Two commands with "||" have one.
if [ -f "$1" -o -d "$1" ]; then echo "exists"; fi
