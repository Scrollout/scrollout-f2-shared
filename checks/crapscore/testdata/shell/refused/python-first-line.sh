# The command only writes a file, but the first line of the here-document names an interpreter.
cat >"$1" <<'PROGRAM'
#!/usr/bin/env python3
print("one")
PROGRAM
