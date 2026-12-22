---
sources: [tests/evaluation/replay_test.go, tests/evaluation/free_reviewer_test.go, tests/evaluation/review_test.go#matchDefects, tests/evaluation/summary/main.go#printSets, tests/evaluation/summary/main.go#replaySets, tests/evaluation/eval_test.go#meaningOnly, tests/evaluation/eval_test.go#TestReplay, tests/evaluation/eval_test.go#onDemand, tests/evaluation/eval_test.go#cloneAt, tests/evaluation/eval_test.go#overlay, tests/evaluation/eval_test.go#withProofBudget, tests/evaluation/eval_test.go#issuesAfter, tests/evaluation/eval_test.go#judgeName, tests/evaluation/eval_test.go#keepJudged, tests/evaluation/eval_test.go#keepRun, tests/evaluation/eval_test.go#runChange, tests/evaluation/meaning/main.go, tests/evaluation/findings_test.go, .github/workflows/eval-replay.yml]
checked: d8a9bc1c1
---
# Replay set — real misses, played again

The fixtures ([Evaluation — four measures](evaluation.md)) plant defects
a person invented. The replay set holds what the line really got wrong
on DomoticsCore, TraceGlass and workline, at the commits it happened on,
so a change to a role is measured on it before and after.

## What a case is

- An evaluation case (same `run`, `grade`, `review`), under
  `tests/evaluation/replay/<role>/`.
- `given.clone: {repo, base, head}`: the repository on github.com; the
  run sees `main` at `base` and the branch `change` at `head`. It is
  cloned from a mirror in the user's cache
  (`~/.cache/workline/eval-mirrors/`), made and fetched on the first run.
- The run reads the project's own `.workline/config.yaml` at `head`, as
  the line did. `given.config`, when present, sets only the keys it names
  over it and drops none.
- One setting is added: a developer's `proof-seconds`, unless the
  project's config at that commit sets it, is twice the tester's
  `suite-max-seconds`, so a red proof has time to run its base and sort
  its reds: on workline, the 3000 s its config sets today
  ([why](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/developer-act-not-fault-2026-12.md#the-proofs-budget)).
- `given.forge`: the issue and the pull request as they read then.
- `about` names each point, who found it, and what the line said then.

## The sets, and their score

| Set | Files | Score |
|---|---|---|
| Reviewer misses | `reviewer/<repo>-<n>-*` | recall: points found; unplanted Importants as `extra`, not failed |
| Reviewer, moved from the held-out set | `reviewer/wl-<n>-*` with a `grade` and no `review` ([moved](heldout.md#moved-to-the-tune-set)) | by meaning, its grade's questions: needs `WORKLINE_JUDGE`; with none, the case is skipped before it plays. Its rows' `measure` reads `graded`: the summary sums them in `reviewer/graded`, apart from the recall of `reviewer/miss` |
| Reviewer kept catches | `reviewer/kept-*` | a true finding caught then, then fixed: lost cases |
| Reviewer clean | `reviewer/clean-*` | merged, nobody sent it back: false Importants fail |
| Documentalist | `documentalist/*` | wrong claims fixed, a true page vouched for; one judge check on false edits |
| Product owner | `product-owner/*` | by meaning, a point a question: [below](#the-product-owners-set) |
| Developer | `developer/*` | the missing work done; no "Closes" over work left out |
| Tester | `tester/*` | a Draft opened; a test declared for each scenario left with none, or with a weak one, then |

A reviewer replay is scored stricter than a fixture:

- **An Important only**: a nit at a planted place finds nothing.
- **One finding, one point**: findings and points are paired, each at
  most once, a finding of the point's own lens first.
- **Outside the change too**: an Important at a planted place off the
  changed lines counts, unless the judge refused it.
- **An issue place is the intent lens's**: a finding quoting `#139`
  finds only an intent point.
- **False Importants fail a clean change only**: on a miss or a kept
  catch they are `extra` in the measure, unverified.

A tester replay is the issue as the tester read it, on the commit its
Draft started from:

- **What its checks see**: the Draft, and a test declared for each
  scenario the Draft then left with no guard ("kept as today … nothing
  guards it") or with a test proving less than its Then.
- **What they do not**: whether a test proves its scenario. `about`
  says, a scenario each, what a sound test does and the weak one to
  refuse: read the tests against it, or give both to a judge.
- **Not counted**: a scenario no host test can prove, or whose Then a
  text read satisfies, is named so in `about`.
- **DomoticsCore**: the case adds a `draft-command` and `module-files`,
  so the Draft's proof runs one component, not every native suite.

Misses alone would reward a role that says more: a change is kept only
when it raises recall without losing a kept catch or adding a false
Important on a clean change.

## The product owner's set

The role writes issues, never files: its judge reads the issues as the
run left them (labels, body, comments) and what the run said it did,
never a diff. It is told that `about` is what happened then, and to
judge this run alone.

- **A point is a question on the meaning**, or a check on the forge's
  state (`sh` on `../forge.json`): "is every Then seen by running?",
  "no `## Assumptions`". Never a place.
- **A judge check may start with its name in brackets**
  (`[threshold] Is every bound …`): a failure says the name, so a case
  with several questions tells which point was lost.
- **`<repo>-<n>-*`**: a real miss, the issue as it read before the role
  acted. `about` says when the role's instruction was later written on
  that very issue: a pass there shows the edit landed, nothing more.
- **`held-*`**: the same kinds of point on issues no instruction was
  written on. They say whether a rule holds beyond its examples.
- **`kept-*`, `clean-*`**: a right question to keep, an issue refined
  or readied with nothing sent back. A change that asks more, or
  readies less, loses them.
- **Reported apart**, in `about`: a point the role cannot reach from
  what it is given (the developer's bounds: `[person-ci]`), and a
  question only the owner can say was his to answer
  (`owner-choice-waits`).
- `status: pass` is a guard, not a point.
- `WORKLINE_EVAL_KEEP=<folder>` also keeps each question asked, what
  the judge read and what it said, one `.md` file a question beside the
  run folders: a yes leaves no other trace.

## Scored by meaning

The score above is by place: any Important quoted on a planted line earns
the point, and the same finding quoted elsewhere earns nothing. It rewards
an arm that says more, and it cannot compare a reviewer that quotes the
issue with one that quotes the code. The scorer in
`tests/evaluation/meaning` asks what each finding says.

- **The points**: `points.yaml` states each planted defect as the owner
  sent it back, what does not count as saying it, and its kind: out of
  the diff, weak or missing test, issue not delivered, in-diff code. A
  point marked `out` (ambiguous, duplicate) is judged and left out of
  the score.
- **The judge is blind**: it gets a case's points and every finding of
  one run, each with its place, title and body. Never the arm, its
  model, the lens, the severity, nor what the engine's judge said.
- **Per point**: which findings say it, which say a part of it, and the
  words quoted. A run earns the point when an Important shown says it.
  Said only by an Important the engine's judge refused, or only by a
  nit, is counted apart.
- **Clean changes**: the judge reads the repository at the change's head
  and says of each Important shown: true defect, nit or false alarm.
- **Twice**: each judgement is asked twice, and a third time when the
  two differ; the middle verdict holds. Judgements are kept, so scoring
  again asks only what is new.
- **One judge for every arm**: `claude:opus@medium` unless `-judge`
  names another, `claude:<model>@<effort>` or `cmd:<any command>`.

```sh
WORKLINE_EVAL_FINDINGS=runs.jsonl WORKLINE_EVAL_ARM=before WORKLINE_EVAL=claude \
  go test -count=3 -timeout 120m -run 'TestReplay/reviewer/' ./tests/evaluation/
go run ./tests/evaluation/meaning -findings runs.jsonl -out scores/
```

- `WORKLINE_EVAL_FINDINGS` keeps each run's findings whole, a JSON line
  a case run, under the arm `WORKLINE_EVAL_ARM` names. Any reviewer can
  write the same lines: `arm`, `case`, `tokens_in`, `tokens_out`, and
  `findings` (`place`, `severity`, `refused`, `title`, `body`).
- `scores/scores.tsv`: a row per point and run, with both judgements.
- `scores/summary.md`: per arm, the points said a run with their mean
  and spread, by kind of point, the Importants on no point, the false
  alarms on clean changes, the tokens.
- It costs about 4k tokens a judgement on a miss, about 50k on a clean
  change with an Important shown.

## Run one role's set

```sh
WORKLINE_EVAL=claude go test -count=3 -timeout 120m \
  -run 'TestReplay/reviewer/' ./tests/evaluation/
go run ./tests/evaluation/summary     # per case and per set, a workline commit each
```

- `-run 'TestReplay/<role>/'` picks a set; `TestReplay/reviewer/kept-`
  or `clean-` a part of one; one case by its name.
- `-count=3`: each case three times. The summary says, per case,
  how many runs earned every point (`2/3`) and the worst; per set, the
  cases full in every run. A commit's runs are never pooled with
  another's: a before and an after stay apart. The commit is the last
  to change the engine, the roles, the cases, the replays or the code
  scoring them; a fixture's runs stay pooled.
- Each run appends a line to `results.tsv`, with its tokens; its
  judge's go apart, in `judge tokens`.
- `WORKLINE_JUDGE` is needed for the documentalist's judge check and the
  product owner's questions. With none, a case whose every check is a
  judge question is skipped before it plays: its run would score
  nothing.
- A case moved from the held-out set keeps its `output`, but its rows
  are the tune set's: only `TestHeldOut`'s read `heldout` in `measure`.
- `WORKLINE_EVAL_KEEP=<folder>` keeps what each run left, a folder a
  case and run: the run folders (tasks, answers, calls) and the change
  the role made (`change.diff`): the branches it pushed, then its working
  tree, less `.workline/config.yaml` while it holds the config the
  harness wrote (a role's own edit of it shows). The repository goes
  with the test; why a point was lost is read there.
- `given.needs` names what a case needs on the machine: PlatformIO
  (`pio`) for DomoticsCore's developer and tester cases, `$ANDROID_HOME`
  and `java` (a JDK 21) for TraceGlass's. Missing, the case is skipped
  ("no toolchain"), never scored.
- `$WORKLINE_EVAL_HEAVY`, set to anything, plays the four workline
  tester cases whose tests are conformance cases or `internal/doctor`'s:
  the whole conformance suite, or a test binary of several gigabytes.
- `TestReplay` runs only when `-run` names it: never in the weekly run
  nor in a plain `go test ./...`.
- With no agent, `TestReplayCasesLoad` reads every case strictly, and
  `TestReplayCasesPointRight` checks each reviewer place's text at its
  head when the mirror is in the cache.

## A free reviewer, to compare

`TestFreeReviewer` plays the reviewer's set with no role: one
`claude -p` call on the checkout, read tools and read-only commands, the
maintainer's question ("the defects you would block the merge on"),
no lens, no judge, no quote check.

```sh
WORKLINE_FREE_REVIEWER=claude:sonnet@medium WORKLINE_EVAL_RESULTS=free.tsv \
  go test -count=1 -p 1 -parallel 3 -timeout 120m -run 'TestFreeReviewer/' ./tests/evaluation/
```

- Each `BLOCK <path>:<line>` (or `BLOCK #<n>`) it writes is an
  Important, on the change when its file is one the change touches;
  `scoreReview` scores it as a reviewer run.
- Its rows go to `WORKLINE_EVAL_RESULTS`, with fresh and cache tokens;
  `WORKLINE_FREE_TRANSCRIPTS` keeps each call's messages and answer.
- The clone is sealed before the call: the branches and tags after the
  change, the reflogs and the mirror it borrowed objects from are gone,
  so the agent cannot read the fix (`TestSealClone`).

## On GitHub's runners

[eval-replay.yml](../../../.github/workflows/eval-replay.yml), by hand,
runs a set off a person's machine, each case of each run its own job:

```sh
gh workflow run eval-replay.yml -f ref=<branch|refs/pull/<n>/head|sha> \
  -f run='TestReplay/developer/' -f eval=claude -f judge=claude:opus -f runs=3
```

- The toolchains are there: PlatformIO, a JDK 21, the runner's Android SDK.
- Claude Code's shell is there: bubblewrap and socat, without which a
  role in a worktree finds its agent unavailable.
- `env` takes more `WORKLINE_*` variables, `KEY=VALUE` separated by
  spaces or `;`, and Claude Code's `ANTHROPIC_DEFAULT_OPUS_MODEL` and
  `ANTHROPIC_DEFAULT_SONNET_MODEL`: the model the `frontier` and
  `standard` tiers' aliases name.
- `cli` is the Claude Code version installed, the pin by default.
- `run` names cases as `go test -run` does, in `TestEvaluation`,
  `TestReplay` or `TestHeldOut`; `runs` times each, at most 256 jobs.
  A case is named by its `case:` line, as its subtest is, not by its
  file: a case moved from the held-out set may be named apart from its
  file, when another role's held-out case keeps that name.
  `TestReplayCasesLoad` checks the plan reads each replay case's name as
  its subtest's.
  A `|` goes inside one element, as `TestReplay/(developer|reviewer)/`;
  outside parentheses it is refused.
- A job whose case did not run, pass, fail or skip itself fails: no
  measure is lost without a word.
- One case a job: a developer case takes up to ~75 min, and a job
  holding several hit its 4-hour limit on 2026-12-06, losing the cases
  still running.
- `parallel` caps the jobs at once, 10 by default.
- Every job checks out one commit, the one the ref named when the plan
  ran: a commit landing on a branch during a dispatch, which runs for
  hours, is not measured, and splits no run.
- Each job's artifact holds its `results.tsv` lines and its log; the
  runs kept too when the branch reads `WORKLINE_EVAL_KEEP`,
  `WORKLINE_EVAL_FINDINGS` or `WORKLINE_FREE_TRANSCRIPTS`.
  `eval-replay-rows` holds every job's lines, to append to `results.tsv`.
- The ref's code runs with the agent's login: dispatch only a ref whose
  code you trust, never a fork's pull request head.

## Cost

Prompt sizes measured with a fake agent (0 tokens), and three cases run
for real on 2026-11-25 (the reviewer on Sonnet, its judge on Opus):

- A reviewer case: 18–53k tokens (lenses' call 8–38k, judges the rest);
  about 38k on average. DomoticsCore #273's prompt is the largest, about
  4 times the median.
- The reviewer's set, one run: about 0.9–1M tokens; at `-count=3`,
  about 3M. Run a part (`kept-`, `clean-`, one case) while iterating;
  the whole set before and after a change.
