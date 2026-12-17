#!/bin/sh
# A cmd: agent that fails, as an agent not logged in does: the product
# owner's run at a guard decides nothing.
cat >/dev/null
echo "Not logged in" >&2
exit 1
