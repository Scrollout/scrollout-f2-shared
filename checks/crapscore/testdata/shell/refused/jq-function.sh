# A function of jq is code, and nothing measures it.
echo "start"
jq 'def double: . * 2; .size | double' "$1"
