---
sources:
  - scripts/seeds.sh
  - scripts/round-l.sh
  - tests/evaluation/round/main.go#prepareCopy
  - tests/evaluation/round/main.go#doctorSays
  - tests/evaluation/round/main.go#seedsOf
  - tests/evaluation/round/main.go#lineConfig
  - tests/evaluation/round/copies.yaml
  - tests/evaluation/round_test.go#TestRoundChains
  - tests/evaluation/round_test.go#scoreCase
  - tests/evaluation/round_test.go#chain.runFor
  - tests/evaluation/round_test.go#readChain
  - tests/evaluation/round_test.go#keptResults
  - tests/evaluation/round_test.go#roundSummary
  - tests/evaluation/round_test.go#waitsOn
  - tests/evaluation/meaning/main.go#askerOf
  - tests/simulator/check_test.go#seeds
  - tests/evaluation/fingerprint/fingerprint.go#New
  - tests/evaluation/fingerprint/apart_test.go#roundApart
checked: 10dd995f0
verified: agent:claude-code
---
# The tooling of the V1 rounds: seeds, Round L, the chain scorer (2026-12-14)

**Question.** [ADR-0078's gates](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#the-gates-and-the-date)
ask, on the candidate's day, 3,000 simulator seeds, Round L (12 chains
on 4 local copies seeded from real issues) and its chains scored
against the maintainer's recorded judgements, with [the bars
kept](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#the-bars-kept-and-set).
How is each run, and what does each borrow?

Words used below: a **chain** is one issue carried by the line to a
merged change; a **copy** is a clone of a real project at a past commit.

## 1. Seeds: `scripts/seeds.sh`

```sh
scripts/seeds.sh <commit>                      # 3,000 seeds, 4 processes side by side
scripts/seeds.sh --seeds 20 --shards 2 HEAD    # a try
```

- **Borrowed whole**: the simulator's seeds already read `SIM_SEEDS`
  and `SIM_SEED_BASE` (`tests/simulator/check_test.go#seeds`), as the
  night's job does
  ([conformance, the simulator](../spec/conformance.md)). The script
  only splits the seeds into slices run side by side, on a worktree of
  the commit.
- **The clocks on**: the simulator runs on its own clock, the forge
  dating the line's comments; the first slice also runs every other
  test of the simulator once, the full chain included
  (`SIM_CHAIN=1`).
- **The summary**, `summary.md` in its folder
  (`~/.cache/workline/seeds/<commit>` by default):
  - **pass**; **red**, each trace or pair skipped with its issue
    (`red: #n`); or **failure**, each seed that failed, its trace and
    property, and the line that replays it (`SIM_SEED=<n>`, or its
    shrunk script);
  - a slice counts only when its process exited 0 and `TestSeeds`
    passed in its log: a test binary killed, or one that never built,
    names no failed test, and is a **failure** too ("Shards broken");
  - exit 0 on pass or red, 1 on a failure.
- **Its folder**: `--out` must be new, empty or an earlier run's
  (a `.seeds-out` marker); an earlier run's slices are removed first,
  never read into this one's. The script touches no worktree of the
  person's but its own, and a kill or Ctrl-C stops its slices before
  their worktree goes.
- **Time**: 100 seeds take 3 to 5 minutes (the comment on `seeds`).
  On 2026-12-14, 20 seeds in 2 slices took 13 minutes, the slice that
  runs every other test the longest. Not measured yet at 3,000.

## 2. Round L: `scripts/round-l.sh`

```sh
scripts/round-l.sh prepare ~/round-l --candidate <commit>
scripts/round-l.sh drive ~/round-l --ai claude --passes 60 --every 300
scripts/round-l.sh score ~/round-l --judge claude:opus@medium
```

- **prepare** builds the engine at the candidate into `<dir>/bin`: the
  pin, its roles built in. Then, for each copy of
  `tests/evaluation/round/copies.yaml`:
  - a clone at the copy's commit, from the mirror the replay cases use
    (`~/.cache/workline/eval-mirrors`), fetched when missing;
  - its `origin` a bare repository beside it, `origin.git`: nothing is
    pushed to a real forge;
  - the project's own `.workline/config.yaml` at that commit, the
    copy's `config` over it, both over `autonomy: normal`: a copy that
    sets no level of its own has a product owner that readies a bug
    with no person's yes; one that sets it keeps it. Each key is set
    on the project's file as read: its other values keep their style
    and comments, so a test of the copy that reads a line of its config
    passes on the round's base as at the copy's commit. Set over all:
    - `forge: local` and `merge: {autonomy: normal}`, so a bug merges
      by policy ([the line with no forge](../local-line.md));
    - the product owner's `acts.ask.wait: 30m`, so a bug's question
      with no answer wakes the role to weigh its assumption, and its
      drafts are taken as written, within a drive of 60 passes 5
      minutes apart; the default 24 h outlasts it
      ([how long a question waits](../../roles/product-owner/docs/settings.md#how-long-a-question-waits)).
      Woken, it may take none: the question then waits on its
      reporter, whom the drive plays only where the recorded history
      holds the answer (below);
  - its own git hooks, handing over to the candidate, never to the
    person's installed engine;
  - its three issues opened at `workline:to-refine`, under their real
    numbers, so the cases' checks and the roles' branches name them
    alike;
  - `workline doctor` kept in `doctor.txt`; what the copy's suite needs
    and the machine lacks said (`pio`, `$ANDROID_HOME`, `javac`).
  - `doctor: ok` unless the doctor finds a problem, or the copy's test
    command cannot run here (not set, or failing on HEAD): its issues
    would never get past their tests. Its other warnings, a lint tool
    missing, leave it ok.
  - One candidate a round folder: a folder prepared on another is
    refused before anything is built, its engine left as it was.
- **drive**: each pass, on each copy, `workline route reconcile` then
  `workline follow`, as the round of 2026-11-11 did every 5 minutes
  ([#1266](https://github.com/JN0V/workline/issues/1266)). Each run's
  result is kept in `<copy>/log/`. The person answers on the copies,
  as on any local line: `workline issues label`, `comment`.
  - **A reporter's answer**: where the product owner asked its
    reporter (its mark `product-owner/ask` on an open issue) and
    `round.yaml` holds the answer from the recorded history, the drive
    posts it once, with `workline issues comment`, its text followed by
    a line saying it is the drive's, not a person's; the pass says so,
    and `<copy>/log/answered.tsv` keeps it (when, the issue, the pass).
    The score counts it as the drive's answer, never as a person's yes.
    Any other question waits on its reporter.
  - **A person's yes**: a task's or an enhancement's proposal waits
    on it (`workline:proposed`), and each pass says which issue waits.
    The person gives it by hand at any pass, on that copy:
    `workline issues label <n> --add workline:accepted --repo <dir>/<copy>/repo`.
  - **At merge too**: the developer's merge request of a task or an
    enhancement waits on a person's yes again; `follow` says so (its
    finding `waits-for-a-yes`), and the pass says which waits. By hand:
    `workline issues label '!<n>' --add workline:accepted --repo …`.
  - **Or the drive gives it**, when the person starts it with
    `--accept` for a round left to run alone: at the pass it sees
    `workline:proposed` on an issue not a bug, or `follow` says a
    merge request of such an issue waits for a yes, the same command;
    the pass says so, and `<copy>/log/accepted.tsv` keeps it (when, the
    issue or `!<n>`, the pass). Never a bug's: the bar counts bugs
    merged with no person's yes.
  - The engine drops a repository's run folders past its last 50:
    each pass copies them into `<copy>/runs/`, and the scorer reads
    both. A run the engine's tally names and neither folder holds fails
    the score: its cases and tokens would not be whole.
  - A step that fails is said and the drive goes on; it exits 1 at its
    end. A copy whose work tree does not go back to `main` is skipped
    for that pass.
  - Each pass prints a line a copy: each issue and merge request with
    its number, state and labels, a merge request's branch; no title,
    so a long one hides no other. A copy with none says so; one whose
    list could not be read says so, its error kept in `<copy>/log/`.
  - **Idle passes**: a pass where every copy's reconcile said `nothing
    due` and neither sent a stale issue back to refine nor brought a
    merge request's head up to date, and the drive gave no yes
    (`--accept`). A step that fails, or a copy skipped, is never idle.
    After `--idle` of them in a row (6, 25 min apart at 300 s), the
    drive says so once, until a pass moves again; with `--stop-idle` it
    ends there. `--idle 0` says nothing.
- **round.yaml** records the engine, its commit, and each copy: its
  commit, the `main` the chains start from, each issue with the replay
  cases that hold it, and the round's plan from `copies.yaml`, written
  before the round:
  - `waits`: the person's wait its chain may end on, from the
    recorded history: its kind, `on` (`answer`, its reporter's answer
    to the product owner's question; `proposal`, a yes on its proposal;
    `merge-request`, a yes on its merge request), and `why`. A chain
    that ends on a wait not planned, or of another kind than planned,
    is a miss;
  - `answer`: its reporter's answer as the recorded history gives it,
    one line, which the drive posts (below). A plan naming an issue the
    copy does not seed is refused.

### The copies

| Copy | Source | At | Issues | Their recorded judgements |
|---|---|---|---|---|
| C++ | [DomoticsCore](https://github.com/JN0V/DomoticsCore) | `c42c667` | 168 (bug), 167 (task), 189 (bug) | developer and reviewer on 168 and 167; tester and reviewer on 189 |
| Kotlin | [TraceGlass](https://github.com/JN0V/TraceGlass) | `8d3965c` | 4, 5, 6 (bugs) | product owner, tester, reviewer on 4; tester, reviewer on 5; tester on 6 |
| Go | [workline](https://github.com/JN0V/workline) | `dccd37b` | 2077, 2085, 2143 (bugs) | tester, reviewer on 2077; product owner, tester on 2085; tester on 2143 |
| Python | [encode/httpx](https://github.com/encode/httpx) | `189fc4b` | 3411 (bug), 3380 (bug), 3418 (enhancement) | none |

- **Chosen** so that each copy's commit is the one its replay cases
  start from, its three issues open there, none of a held-out case
  (`TestCopiesIssues` checks it, and `prepare` refuses one).
- **An issue's body** is the one the first role read: the product
  owner's case when there is one, as the person opened it; else the
  tester's or the developer's, refined.
- **A body that asks for a live forge**: Go's 2077 and 2143 asked for
  a run on clones of DomoticsCore and TraceGlass, and a check on a
  sandbox. A developer on a copy cannot do either and leaves the chain
  open for a person. Their bodies are issue files
  (`tests/evaluation/round/issues/`), the recorded ones less those
  lines; their replay cases still score the chains, and read their
  own bodies as recorded.
- **Python**: no replay case is Python. httpx is the Python project
  [the documentalist's study](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/documentalist-genericity.md) read, at
  0.28's time. Its three issues are written from a real issue and two
  real pull requests merged in the six days after the copy's commit
  (`tests/evaluation/round/issues/`, each its source). Their chains
  count for the bars, not against judgements. The Python copy of
  2026-11-11 was another project; its issues are not kept.
- **Bugs**: 10 of 12. A task and an enhancement wait for a person's
  yes, as they would anywhere, whatever the wait: by hand, or the
  drive's `--accept`.

## 3. The chain scorer: `round-l.sh score`

It runs `TestRoundChains` (`tests/evaluation/round_test.go`) on the
round's folder, then the meaning scorer on the reviewer's findings.

- **Borrowed**: the replay harness's `grade`, with its `sh` checks and
  `judge` points, its judge (`WORKLINE_JUDGE`), its rule that a run
  whose agent never answered is not scored; `readReview` and
  `keepFindings` for the reviewer's findings; the meaning scorer
  (`tests/evaluation/meaning`) and its points.
- **The judge**, `--judge`: `claude:<model>@<effort>` or
  `cmd:<command>`, the forms the meaning scorer reads
  (`claude:opus@medium` is its own default), its effort one the engine
  reads (`none` to `max`). The script asks the scorer's own check
  (`-check`): another judge, a blank command among them, is refused at
  once, exit 3, before a test runs, saying why. With none, the
  default, the points are skipped, said so.
- **A chain in the place of a replay run**:
  - the run scored, picked by the case's `run`:
    - the reviewer's: its last run on the developer's merge request,
      not its review of the issue's spec;
    - a case on the issue (event `issue` or `schedule`: the tester's,
      the product owner's; or none: the developer's): the role's runs
      whose target is the issue itself, never one of its runs on a
      merge request, as the tester's frozen guard is. They are read as
      one, as a replay's single run does all the role does on the
      issue: the agent's acts in a first run, the role's own by rule in
      a later one (ready, once the reviewer read the spec). The status
      is the last run's; the findings, notes, acts and calls are all
      of theirs;
    - each run read from the result the drive kept in `<copy>/log`, as
      the engine printed it: it holds the findings of the acts the run
      applied, which its `verdict.yaml` does not; a run no drive kept,
      from its `verdict.yaml`;
    - a case on another event: not scored, said so;
  - the copy's `workline/*` branches in an `origin.git` beside a clone,
    `main` at the chain's start;
  - the local forge written as the simulated forge's `forge.json` the
    cases' checks read.
- **What is scored** for each replay case the issue came from:
  - a product owner's, tester's or developer's case: its checks and
    points, passed of those asked;
  - a reviewer's case: its findings, for the meaning scorer to say
    which of the maintainer's points they state. Its points by place
    are left out: they place the defect in the case's change, not in
    the chain's.
  - a role that never ran where its case runs, or whose agent was
    asked there and never answered, or that asked it nothing and did
    nothing: **not reached**, never 0;
  - a role that asked its agent nothing there but acted by its rules
    alone (it readied the issue): its checks are scored, the row says
    `by rule: no agent call` and the acts.
- **The bars**, in `score/summary.md`, each counted over every chain,
  none taken out after the round, each said met or not
  ([the amendment of 2026-12-20](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-20-round-ls-bars-read-the-line)):
  - reviewed and green: the developer's merge request, the line's
    verdict `pass` on its last head (the bar: 11 of 12, one short at
    most);
  - bugs merged with no person's yes, of the bugs merged (the bar:
    each, a bug merging by policy): a person's `workline:accepted` on
    the merge request, or on the issue, there still or kept by the
    product owner's record of an act done on it. A bug not merged is
    not counted here: it counts in reviewed and green;
  - the drive's yes and the drive's answers (`accepted.tsv`,
    `answered.tsv`), shown apart (`drive's yes`, `drive's answer` in
    `chains.tsv`), never counted as a person's yes;
  - a person's wait the issue says, on a chain not merged, read from
    the line's keys on the issue, never its prose: its product owner's
    question to its reporter with no answer nor assumption (its mark
    and record) while the issue is in refine, read first; its proposal
    at `workline:proposed`; or its merge request, not labelled
    `workline:accepted` since, that `follow` last said
    `waits-for-a-yes`. One `round.yaml` planned, of that kind, is
    counted apart; one it did not, or of another kind, is a miss (the
    bar: 0);
  - a silent stall: a chain not merged, no person's wait said on the
    issue, whatever reconcile says (the bar: 0);
  - a block after a person's answer: a chain the drive answered, not
    merged, no person's wait said on the issue since (the bar: 0);
  - each chain not merged, listed for the owner to judge its wait:
    what the line says it waits on, the message of its last
    reconcile's `state-waits` on it, as written, since the first of the
    reconcile runs in a row that said one; what the issue says; whether
    the round planned it; its labels; and the line's last words on its
    issue. The verdict on each is the owner's.
- **Its place**: `round_test.go` sits among the harness's files, but a
  held-out measure's fingerprint leaves it out, as it leaves out
  `tests/evaluation/round/` (`tests/evaluation/fingerprint`): it reads
  no held-out case, so a measure recorded before is reused after.
  `TestRoundToolingApart` keeps it so: no `init`, `TestMain`, package
  variable nor method on a harness type in it, none of its names used
  by another harness file.
- **Files**: `score/chains.tsv` (a row a chain: state, merge request,
  verdict, merged, a person's yes, the drive's yes, the drive's
  answer, fresh tokens),
  `score/cases.tsv`, `score/meaning/` with a judge.

## What none of this does

- **Round G** (the two trial copies on GitHub) and **decision 18's
  GitLab chain** have no script here: they run on real forges, under
  the person's accounts, as [`scripts/try-release.sh`](../../scripts/try-release.sh)
  does for one copy.
- **Silent stall** is counted by the scorer from the line's keys on
  the issue, never judged: the verdict on each wait listed is the
  owner's; the simulator's oracle (`tests/simulator/check_test.go`)
  judges it on traces.
- **A held-out measure**: the rounds use tune-set cases only; a chain
  that passes on them proves the chain runs on real code, less about
  judgement ([the gates' review](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-v1-gates-2026-12/README.md#1-which-projects-can-carry-the-live-part)).

## Sources

- The gates and bars: [ADR-0078, decision
  11](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#the-gates-and-the-date);
  the review behind them: [the course to V1's
  gates](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-v1-gates-2026-12/README.md).
- The 2026-11-11 round: [#1266](https://github.com/JN0V/workline/issues/1266).
- httpx's items: [issue 3411](https://github.com/encode/httpx/issues/3411),
  [pull request 3380](https://github.com/encode/httpx/pull/3380),
  [pull request 3418](https://github.com/encode/httpx/pull/3418), read
  on 2026-12-14.
