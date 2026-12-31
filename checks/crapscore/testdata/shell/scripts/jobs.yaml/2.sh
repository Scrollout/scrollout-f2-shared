set -e
# line: 20
awk '$1 != "" { print $1 }' list
