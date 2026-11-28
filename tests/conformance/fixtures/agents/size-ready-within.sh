#!/bin/sh
# A cmd: agent playing the product owner on a small issue in refine: it
# readies issue $1 and says its size prediction in its comment, the
# issue within its normal.
cat >/dev/null
cat <<TEXT
- ready: {issue: $1, why: "Size prediction: 2 scenarios, one file, within its normal of 400k fresh tokens."}
TEXT
