# "-a" has no defined order. Two commands with "&&" have one.
if [ -f "$1" -a -r "$1" ]; then echo "readable"; fi
