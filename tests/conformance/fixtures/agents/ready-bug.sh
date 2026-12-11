#!/bin/sh
# A cmd: agent playing the product owner on a bug in refine: it readies
# issue $1 without `too-big`, its size within its normal (#2551's
# negative).
cat >/dev/null
cat <<TEXT
- ready: {issue: $1, why: "multiplying and dividing are one change within its normal"}
TEXT
