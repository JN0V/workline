---
sources:
  - tests/simulator/sim_test.go
  - scripts/try-release.sh
  - tests/evaluation/heldout/reference.yaml
checked: d59c845ae
verified: agent:claude-code
---
# The course to V1: shorter gates, and where the live part runs (2026-12-13)

**Question.** [ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md)
asks, before V1, 1,000 simulator seeds green 3 nights running (G3)
and 7 quiet days on a live project. The maintainer found both too
long. Which gates can be shorter and still mean something? Which real
projects can carry the live part, if not DomoticsCore alone? What date
follows?

An independent review answered in three versions on 2026-12-13, each
revised on the maintainer's answer to the last. Read-only: nothing
run, nothing changed. Code read at `origin/main` `d59c845ae`; times are
UTC. This page keeps the third version whole in substance, and what
the first two found that it relies on. The decisions are in [the
amendment of
2026-12-13](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-13-step-2-decided-shorter-gates-v1-on-12-18-at-the-earliest).

Words used below:

- **A chain**: one issue carried by the roles to a merged pull request.
- **A trial copy**: a copy of a real project kept for end-to-end runs
  ([ADR-0071](../../adr/0071-the-line-runs-a-pinned-release-tried-on-a-copy.md)).
- **A replay case**: a real issue, its commit and the maintainer's
  recorded judgement, replayed on today's role.
- **DomoticsCore**: the maintainer's C++ project, the line's live
  proof ([ADR-0078 §7](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#7-one-release-a-day-domoticscore-pinned-and-labelled-daily)).
  **TraceGlass**: his Android app, in Kotlin.

## Conclusions

- **The live part fits in one day, not a window of days.** The V1
  acceptance round of 2026-11-11 did it: 9 real chains on 3 copies,
  on the local forge, engine pinned, nothing pushed
  ([ADR-0052](../../adr/0052-v1-0-when-the-core-roles-are-out-of-beta.md#amendment-2026-11-11-1266-v1-accepted)),
  19 to 177 minutes each ([#1266](https://github.com/JN0V/workline/issues/1266)).
  Run it again, larger, on the candidate.
- **DomoticsCore need not carry the gate.** The best carriers are the
  two trial copies (10 real open bugs between them) and local copies of
  DomoticsCore, TraceGlass and workline, seeded with real issues.
  TraceGlass itself is a poor carrier: 3 real issues, none a bug.
- **Real issues exist in number, none invented**: 63 replay cases hold
  a real issue, its commit and the maintainer's judgement (51
  DomoticsCore, 12 TraceGlass); workline has 7 open bugs ready to build.
- **The simulator can replace the 48 hours** once step 2 closes three
  named gaps. What is then no longer proven is small and named: that
  real time on a real forge fires the clocks.
- **Earliest V1 decision: Friday 12-18**, every role passing its first
  measure. Likely 12-19 to 12-21: the tester scored 5.32 of 10 on
  12-11, and five rule lots in three days is fast.

## 1. Which projects can carry the live part

| Project | Language | Line there today | Real issues for a chain | Setup | Risk |
|---|---|---|---|---|---|
| [TraceGlass-trial](https://github.com/JN0V/TraceGlass-trial) | Kotlin | `merge: normal`; pinned v0.91.0, its upgrade open since 12-09 | 6 open bugs (4 ready), 2 enhancements | One pin; `scripts/try-release.sh` targets it by default | None: a trial copy |
| [DomoticsCore-trial](https://github.com/JN0V/DomoticsCore-trial) | C++ | `merge: normal`; engine named by a variable | 4 open bugs: 3 in refine with drafts, 1 blocked | Set the variable. Last push 11-15: check its workflows with `workline doctor` | None: a trial copy |
| Local copies of DomoticsCore and TraceGlass | C++, Kotlin | As on 11-11: copies on the [local forge](../../local-line.md), nothing pushed | Seeded from 51 DomoticsCore and 12 TraceGlass replay cases | A script from a case to a copy: half a day | None: issues stay in the clone |
| A local copy of workline | Go | The line is off workline until V1; a copy touches nothing | 7 open bugs ready; 30 workline replay cases | Go toolchain; about 10 minutes a suite run | None. It rehearses the line's return on workline |
| [DomoticsCore](https://github.com/JN0V/DomoticsCore) itself | C++ | `cautious`, `normal` decided | 12 bugs, 10 tasks open | The config change | Real project: a revert is the veto. A watch, not the gate |
| [TraceGlass](https://github.com/JN0V/TraceGlass) itself | Kotlin | `cautious`, pinned v0.103.0 | 3: one enhancement, two tasks on CI and signing, which only a person writes | Pin, config | A published app. Little to observe |
| The maintainer's other repositories | JS, TS, Python | No workline | None: issues would be invented | Install, write issues | Against "real issues" |

- **Held-out cases stay out of every round** (4 DomoticsCore, 49 workline).
- **A limit of replay-seeded chains**: tune-set cases were used to
  write fixes. A chain that passes on them proves the chain runs on
  real code with real agents. It proves less about judgement; the
  held-out runs carry that.

## 2. Parallel copies instead of calendar days

- **It works for chains.** Copies are independent. On 11-11, 9 chains
  ran on 3 copies, `reconcile` and `follow` every 5 minutes (every
  figure here: [#1266](https://github.com/JN0V/workline/issues/1266)).
  The longest took 177 minutes (a C++ feature), the shortest 19 (a
  Kotlin bug).
- **What bounds it:**
  - tokens: 1.83M fresh for 9 chains, about 200k a chain; 20 chains is
    about 4M. Not checked against the quota;
  - build time: C++ chains took 118 to 177 minutes, Kotlin and Python
    19 to 58;
  - on GitHub, the job token's calls an hour per repository
    ([#2512](https://github.com/JN0V/workline/issues/2512)).
- **What many chains at once still show**: chains that collide. The
  11-11 round found a real conflict between two chains on one file;
  the developer's merge round solved it. Put 3 issues or more on each
  copy at once.
- **What they cannot show**: what needs days. A ready list that grows
  past its limit ([#2708](https://github.com/JN0V/workline/issues/2708)),
  a rule that fires once a week, an outage.

## 3. The clocks: the simulator instead of 48 hours

The simulator's tick is 8 hours (`tests/simulator/sim_test.go:31`):
three ticks are a day, and 3,000 seeds cross many days.

| Clock | Covered today | Gap |
|---|---|---|
| A claim with no code after 24 hours | The simulator and two routing cases | None |
| A question or a draft unanswered | Three conformance cases (routing, product owner) | The fake forge does not date the line's own comments, so a timeout counted from the line's question does not run. An issue in refine has no status once its drafts' timeout is spent ([#2779](https://github.com/JN0V/workline/issues/2779)) |
| The reviewer's 24 hours before a fix merges | Two developer cases | Not in the simulator: its pull request route is empty (`sim_test.go:195-196`) |

- **To close in step 2**: the fake forge dates the line's comments; the
  reviewer runs on the simulator's pull request route; [#2779](https://github.com/JN0V/workline/issues/2779) fixed, or
  skipped with its issue.
- **Then the 48 hours can go.** The clocks run on the candidate commit,
  by 3,000 seeds and by their cases.
- **No longer proven**: that a real day on GitHub fires them. GitHub's
  scheduled runs fired in 1 to 12% of slots
  ([ADR-0075](../../adr/0075-urgent-work-first-and-a-merge-queue-of-our-own.md));
  workline has its own tick for that reason, and the round on GitHub
  runs it for hours, not a day.

## 4. The gates

How each gate went, from the ADR to the third version.

| Gate | In the ADR | Adopted | Still proves | No longer proves | Risk |
|---|---|---|---|---|---|
| Seeds | 1,000 nightly seeds green 3 nights running | 3,000 seeds on the candidate commit, the clock gaps of §3 closed | Random paths and the 24-hour clocks, on the commit that ships | Stability across days of changes | Low. About 75 minutes for three runs |
| Seams | 8 seam tests green | Seams 1 to 7; the forge suite on recordings after V1 | Every hand-off inside the line | That the fake forge answers as GitHub and GitLab do | Medium on GitLab, already after V1 |
| Live | 0 blocks after a person's answer for 7 days; 15 chains judged | **Round L**: 12 chains on 4 local copies (C++, Kotlin, Go, Python), real issues. **Round G**: the two trial copies on GitHub, their open bugs and the release's try. Same day | Real agents carry real needs to a merge, in four languages, on the candidate; the App, Actions, auto-merge and the tick on GitHub | Anything that needs days; a real maintainer's fresh needs | Medium. The watch after the candidate takes it over |
| Judged chains | The maintainer judges 15 chains | Chains seeded from replay cases scored against his recorded points by the replay's meaning scorer; he reads the failures and 3 to 5 samples | His past judgement, applied to today's line, without his time | His judgement on new work | Medium: tune-set cases are in-sample. The result gives the count of each kind |
| Held out | 8 of 10, 6 runs | The same, beside the rounds | Judgement on cases no fix was written from | Nothing | The developer has 6 scored cases: add cases before the candidate |
| V1, then 1.0 | 1.0 released at the V1 decision | V1 is `1.0.0-rc.1`, rolled back by one pin pull request; **1.0 after 15 chains merged with no rollback**, on DomoticsCore, the trial copies and workline; no day count | The long watch, in production, on real work | A fixed number of quiet days | A candidate pulled back: that is its use ([release candidates](../../release-candidate.md)) |

### The bars and the watch

- **Round L's bar**, as on 11-11: 11 of 12 chains reach a reviewed
  green pull request, bugs merge with no person's yes, 0 silent stall,
  0 block after a person's answer. **Round G's**: 5 merges by policy or
  more.
- **DomoticsCore** runs at `normal` from 12-13 beside all this. Its
  merges count in the 15 chains after the candidate. It gates nothing
  before.
- **A dry round first**, on 0.106.0, while step 3 runs: the round's
  scripts and copies are debugged before the candidate's day, and its
  results give a "before".

## 5. The dated plan

Earliest dates. Session pull requests merge by policy (decided
12-13, recorded in
[ADR-0079](../../adr/0079-a-contributors-pull-request-merges-on-an-independent-review.md)), so the maintainer appears only at
guarded files, releases and structural points.

| When | Work | The maintainer |
|---|---|---|
| Sun 12-13 | The amendment. "Before" measure at `d59c845ae`. Step 2: pairs P3 to P6, the reviewer on the simulator's pull request route. Release 0.106.0 | The amendment's label; three structural points (who keeps a branch current; the documentalist on pull requests; a Validation in prose); the release, DomoticsCore's config and pin |
| Mon 12-14 | Step 2: [#2707](https://github.com/JN0V/workline/issues/2707), [#2708](https://github.com/JN0V/workline/issues/2708), [#2696](https://github.com/JN0V/workline/issues/2696); groups, the full chain, the fake forge's dates, [#2779](https://github.com/JN0V/workline/issues/2779), [#2889](https://github.com/JN0V/workline/issues/2889). Engine lot. The rounds prepared | — |
| Tue 12-15 | Tester and developer lots, 3 runs after each. Dry round on 0.106.0 | — |
| Wed 12-16 | Reviewer and product owner lots, 3 runs after each. The whole "after" measure | The reviewer lot's label: its prompts and `role.yaml` are guarded |
| Thu 12-17 | Candidate day, side by side: `1.0.0-rc.1`; 3,000 seeds; Round L; Round G; 6 held-out runs. One page of results | The candidate's label. A role under 8: a second pass, or beta with its score printed |
| Fri 12-18 | — | **V1**: his yes on the candidate, rollback named. The line returns on workline |
| After | 15 merged chains with no rollback, then 1.0 | A revert if needed |

- **A second pass** on one role costs about a day: its lot, 3 runs,
  the rounds again. One pass gives 12-19; the tester's score makes one
  likely.
- **What makes Friday optimistic**: five rule lots in three days. The
  two comparable pull requests took 23 hours
  ([#2804](https://github.com/JN0V/workline/pull/2804)) and 2.6 days
  ([#2769](https://github.com/JN0V/workline/pull/2769)), label waits
  included. Merging by policy removes those waits, not the work or the
  measures.
- **Not checked**: the quota for two rounds and 6 held-out runs in one
  day; whether DomoticsCore-trial's month-old workflows run the current
  engine; which repository the Python copy came from (the 11-11 round
  had one). A probe: DomoticsCore-trial's drafts, waiting since 11-15,
  should show [#2779](https://github.com/JN0V/workline/issues/2779)'s
  path live at its first reconcile.

## What a V1 on 12-18 rests on, and does not

- **It rests on**: the "before" and "after" held-out measures; 3,000
  seeds and the clocks on the shipped commit; about 20 real chains in
  four languages on that commit, 5 or more merged on GitHub by policy;
  the maintainer's recorded judgements applied to them; a rollback that
  is one pin pull request.
- **It does not rest on**: any quiet day on a real project before
  shipping; fresh needs from a real maintainer; GitLab beyond its
  adapter tests; rare events. These move to the watch after the
  candidate.

## The first two versions

- **First**: step 2 faster than planned, step 3 and the live days much
  slower; V1 not before the week of 12-28. It asked a "before" measure
  first, and warned that a red test's fix could patch code step 3
  deletes.
- **Second**, on "on the loop, not in it": what merges without his
  label, which rule rows evidence decides, and a round plus 48 hours
  on DomoticsCore. V1 on 12-21.
- **Third**, on "still too long": the live part on copies, the clocks
  in the simulator. V1 on 12-18 at the earliest.

## Sources

- The 11-11 rounds: [ADR-0052](../../adr/0052-v1-0-when-the-core-roles-are-out-of-beta.md#amendment-2026-11-11-1266-v1-accepted),
  [#1266](https://github.com/JN0V/workline/issues/1266). Scores of 12-11: [ADR-0078's gate log](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#gate-log).
- The simulator: `tests/simulator/sim_test.go:31`, `:195-196`. The
  trial try: `scripts/try-release.sh`. Cases: `tests/evaluation/`. Issues: `gh`, 12-13.
