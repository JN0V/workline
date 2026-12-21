#!/bin/sh
# A cmd: agent playing the product owner as far as its prompt goes: when
# the prompt, its spaces folded, says $3, it answers fixture $1, the act
# that rule asks; otherwise fixture $2, the act a run made without it.
p=$(tr -s ' \n\t' '   ')
case "$p" in
*"$3"*) cat "$(dirname "$0")/$1.yaml" ;;
*) cat "$(dirname "$0")/$2.yaml" ;;
esac
