#!/bin/sh
# A cmd: agent for an issue at max-hops: asked by the product owner to
# weigh it (its task names the guard), it answers $1 — `on`, the issue
# sent on to tests; `refine`, its course changed; `person`, a person
# asked; `noperson`, a blocked naming no person; `wrong`, an unblock
# to ready its checks refuse —; asked by the tester, it writes #3's two
# tests.
task="$(cat)"
n="$(printf '%s\n' "$task" | sed -n 's/.*At a guard on #\([0-9]*\).*/\1/p' | head -n 1)"
case "$task" in
*"Weigh its history"*)
	case "$1" in
	on) echo "- unblock: {issue: $n, to: tests, why: \"the tests were refused for a missing scenario the Validation now has: the next run can settle it\"}" ;;
	refine) echo "- unblock: {issue: $n, to: refine, why: \"the tester and the developer disagree on what multiply means: its Validation must say\"}" ;;
	wrong) echo "- unblock: {issue: $n, to: ready, why: \"its tests are there: it is ready\"}" ;;
	noperson) echo "- blocked: {issue: $n, why: \"the tester and the developer read the scenario apart; the next run can settle it\", person: false}" ;;
	person) echo "- blocked: {issue: $n, why: \"whether multiply takes negative numbers is a product decision\", person: true}" ;;
	esac
	;;
*) cat "$(dirname "$0")/tester-two-scenarios.yaml" ;;
esac
