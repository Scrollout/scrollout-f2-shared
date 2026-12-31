# The interpreter reads its program from the here-document. The line is the first one of the body.
python3 - "$1" <<'PROGRAM'
print("one")
PROGRAM
