# No rule names the test of the next patterns after a branch.
case "$1" in
  a*) echo "starts with a" ;;&
  *z) echo "ends with z" ;;
esac
