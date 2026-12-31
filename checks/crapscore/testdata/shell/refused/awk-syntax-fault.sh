# The syntax of the outer script is correct, but not the one of the awk program.
echo "one"
awk '{ print $1 ) }' "$1"
