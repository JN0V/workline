#!/bin/sh
# A cmd: agent for the reviewer's cases, to prove their scoring without a
# real one (checks_test.go). It is the one reader of a change (docs/adr/0078
# §2): it answers the lines of the file $1/reader.txt, or that it finds no
# blocking defect. Its call reports 100 tokens in and 10 out.
dir=$1
cat >/dev/null
printf 'model: fake-reader\ntokens-in: 100\ntokens-out: 10\n' > "$WORKLINE_CALL"
echo '- note: |'
if [ -f "$dir/reader.txt" ]; then sed 's/^/    /' "$dir/reader.txt"; else echo '    no blocking defect'; fi
