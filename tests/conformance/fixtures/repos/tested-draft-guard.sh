#!/bin/sh
# The tested project with several tests a file, each a function test_*,
# as a Unity or a pytest file holds them, and the tester's Draft for its
# issue #3: one file, two tests red on main and one guard of a scenario
# kept as today, green there. Checked out on the Draft's branch.
set -eu
sh "$(dirname "$0")/tested.sh"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_DATE="2026-01-02T00:00:00Z" GIT_COMMITTER_DATE="2026-01-02T00:00:00Z"
cat > tests/test_add.sh <<'T'
. ./lib.sh
test_add() { [ "$(add 2 3)" = 5 ]; }
T
cat > run-tests.sh <<'RUN'
#!/bin/sh
# run-tests.sh <report>: each function test_* of tests/test_*.sh a test,
# its file its class; exit 1 if one fails.
report=$1 failed=0
mkdir -p "$(dirname "$report")"
{
  echo '<?xml version="1.0" encoding="UTF-8"?>'
  echo '<testsuites>'
  for t in tests/test_*.sh; do
    class=$(basename "$t" .sh)
    echo "<testsuite name=\"$class\">"
    for name in $(sed -n 's/^\(test_[a-z0-9_]*\)().*/\1/p' "$t"); do
      if sh -c ". ./$t; $name" >/dev/null 2>&1; then
        echo "<testcase classname=\"$class\" name=\"$name\" time=\"0.01\"/>"
      else
        failed=1
        echo "<testcase classname=\"$class\" name=\"$name\" time=\"0.01\"><failure message=\"$name failed\"/></testcase>"
      fi
    done
    echo '</testsuite>'
  done
  echo '</testsuites>'
} > "$report"
exit $failed
RUN
git add . && git commit -q -m "test: several tests a file"
git checkout -q -b workline/tester/issue-3
cat > tests/test_orders.sh <<'T'
. ./lib.sh
# Scenario: Two by three
test_two_by_three() { [ "$(mul 2 3)" = 6 ]; }
# Scenario: By zero
test_by_zero() { [ "$(mul 5 0)" = 0 ]; }
# Scenario: Add unchanged (kept as today)
test_add_unchanged() { [ "$(add 2 3)" = 5 ]; }
T
git add tests && git commit -q -m "test: the acceptance tests of #3" -m "Workline-Role: tester"
