#!/bin/sh
# Two issues worked on at the same time, their tests at the end of one
# spec file, on the local forge (`forge: local`). Issue #2, sub(), merged
# first: main holds its test at the end of tests/spec_lib.sh. Issue #3,
# mul(), a bug: the tester's Draft, !1, on workline/tester/issue-3, its
# test at the same place, frozen; the developer's fix, !2, on
# workline/developer/3, its record and the reviewer's verdict on its head
# written as the roles write them, the line's pass in .git/verdict.json.
# `!2` conflicts with main in the frozen spec file alone. main checked
# out, clean. run-tests.sh runs each test_*() of each tests/spec_*.sh.
# EOL=crlf: the spec file's line ends are CRLF, on each side.
set -eu
sh "$(dirname "$0")/tested.sh"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_DATE="2026-01-02T00:00:00Z" GIT_COMMITTER_DATE="2026-01-02T00:00:00Z"
git rm -q tests/test_add.sh
mkdir -p tests lib
git mv lib.sh lib/add.sh
printf 'for f in lib/*.sh; do . "./$f"; done\n' > lib.sh
ends() { [ "${EOL:-}" != crlf ] || sed -i 's/\r*$/\r/' tests/spec_lib.sh; }
cat > tests/spec_lib.sh <<'T'
. ./lib.sh

test_add() {
	[ "$(add 2 3)" = 5 ]
}
T
ends
cat > run-tests.sh <<'RUN'
#!/bin/sh
# run-tests.sh <report>: each test_*() of tests/spec_*.sh a test; exit 1
# if one fails. A spec file sh cannot parse fails each of its tests.
report=$1 failed=0
mkdir -p "$(dirname "$report")"
{
  echo '<?xml version="1.0" encoding="UTF-8"?>'
  echo '<testsuites><testsuite name="tests">'
  for f in tests/spec_*.sh; do
    tr -d '\r' < "$f" > "$report.sh"
    for t in $(sed -n 's/^\(test_[a-z_]*\)() {$/\1/p' "$report.sh"); do
      if sh -c '. "$1" && "$2"' - "$report.sh" "$t" >/dev/null 2>&1; then
        echo "<testcase classname=\"$(basename "$f" .sh)\" name=\"$t\" time=\"0.01\"/>"
      else
        failed=1
        echo "<testcase classname=\"$(basename "$f" .sh)\" name=\"$t\" time=\"0.01\"><failure message=\"$t failed\"/></testcase>"
      fi
    done
  done
  echo '</testsuite></testsuites>'
} > "$report"
rm -f "$report.sh"
exit $failed
RUN
git add . && git commit -q -m "test: one spec file for the library"
base=$(git rev-parse HEAD)

git checkout -q -b workline/tester/issue-3
cat >> tests/spec_lib.sh <<'T'

test_mul_two_by_three() {
	# Given the library, When I multiply 2 by 3, Then I get 6.
	[ "$(mul 2 3)" = 6 ]
}

test_mul_by_zero() {
	# Given the library, When I multiply 5 by 0, Then I get 0.
	[ "$(mul 5 0)" = 0 ]
}
T
ends
git commit -q -am "test: the acceptance tests of #3" -m "Workline-Role: tester"
from=$(git rev-parse HEAD) blob=$(git rev-parse HEAD:tests/spec_lib.sh)
git checkout -q -b workline/developer/3
printf 'mul() { echo $(($1 * $2)); }\n' > lib/mul.sh
git add lib && git commit -q -m "fix: mul for #3" -m "Workline-Role: developer"
head=$(git rev-parse HEAD)

git checkout -q main
printf 'sub() { echo $(($1 - $2)); }\n' > lib/sub.sh
cat >> tests/spec_lib.sh <<'T'

test_sub() {
	# Given the library, When I take 3 from 5, Then I get 2.
	[ "$(sub 5 3)" = 2 ]
}
T
ends
git add . && git commit -q -m "feat: sub (#2)"

mkdir -p .git/workline/issues .git/workline/merge-requests
cat > .git/workline/issues/3.md <<EOF
---
title: mul is missing
state: open
labels: [bug, 'workline:developing']
---

## Need

\`mul 2 3\` fails: there is no mul.

## Validation

- **Two by three:** Given the library, When I multiply 2 by 3, Then I get 6.
- **By zero:** Given the library, When I multiply 5 by 0, Then I get 0.
EOF
cat > .git/workline/merge-requests/1.md <<EOF
---
title: 'test: the acceptance tests of #3'
state: open
labels: []
branch: workline/tester/issue-3
base: main
draft: true
---

The tester's acceptance tests of #3.

<!-- workline-comment -->
The tests of #3, frozen.

<!-- workline:tester-record {"issue":3,"base":"$base","files":{"tests/spec_lib.sh":"$blob"},"tests":["spec_lib.test_mul_by_zero","spec_lib.test_mul_two_by_three"],"covers":{"By zero":["spec_lib.test_mul_by_zero"],"Two by three":["spec_lib.test_mul_two_by_three"]}} -->

<!-- workline:sticky=tester/tests -->
EOF
cat > .git/workline/merge-requests/2.md <<EOF
---
title: 'fix: mul for #3'
state: open
labels: []
branch: workline/developer/3
base: main
---

Closes #3

<!-- workline-comment -->
**The developer**'s record of this pull request, for its next runs and the auditor.

<!-- workline:developer-act {"act":"code","at":"$base","issue":3,"from":"$from","acceptance":["tests/spec_lib.sh"],"code":["lib/mul.sh"],"proof":{"result":"green","passed":3}} -->

<!-- workline:sticky=developer/code -->

<!-- workline-comment -->
**workline reviewer** — 0 findings on the change.

No finding on the commits reviewed.

<!-- workline:at head=$head -->
<!-- workline:record reviewed=$head runs=1 read=all -->

<!-- workline:sticky=reviewer/summary -->
EOF
printf '{"head": "%s", "status": "pass", "steps": [{"name": "reviewer", "status": "pass"}]}\n' "$head" > .git/verdict.json
