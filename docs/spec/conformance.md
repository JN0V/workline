---
sources: [tests/conformance/runner_test.go, tests/evaluation, tests/simulator]
checked: cd4435c24
verified: agent:claude-code
judged: 4354e3b
---
# Conformance — v1 (draft)

The specs say what must happen; these tests prove it does. They are written
before the engine, and they belong to the contract, not to one engine: any
implementation that passes them is a valid engine
([ADR-0001](../adr/0001-engine-in-go.md)).

## Two levels

| Level | Agent | Runs | Answers |
|---|---|---|---|
| **Conformance** | a fake agent replaying recorded proposals | every change, in CI, free | Does the engine obey the contract? |
| **Evaluation** | a real agent | on demand, costs tokens | Does a role do its job well, with this model? |

Conformance never calls a model, so it is deterministic and costs nothing.
Evaluation grades a role on its own, on the same fixtures, with a real agent;
its score is tracked over time rather than passed or failed.

## Layout

```
tests/conformance/
  fixtures/repos/<name>.sh    builds a git repository from scratch, deterministically
  fixtures/agents/<name>.yaml proposals the fake agent returns
  fixtures/roles/<name>/      roles of the tests only, beside the shipped ones
  fixtures/code/<name>/       real code frozen as it was, a case copies it ($FIXTURES)
  cases/<area>/<case>.yaml    one behaviour each
```

A role of the tests tries a mechanism no shipped role uses: `hands-over`
asks for a handoff, which the routing cases follow.

Repositories are built by scripts rather than stored, because a git repository
cannot live inside another one, and because a script shows exactly what the
history contains.

## A case

```yaml
case: committer/internal-code-in-subject
about: A ticket code in the subject blocks the commit, even without AI.

given:
  repo: basic                       # fixtures/repos/basic.sh
  setup:                            # shell lines run in the repo after it is built
    - echo "change" >> main.go && git add main.go
  forge:                            # starting state of the simulated forge, if any
    issues: []
  config: {}                        # .workline/config.yaml for this case

run:
  role: committer                   # or: route: <event>, or: gate: <name>
  event: commit-msg
  input: {message: "fix: AC-3"}
  ai: none                          # none | fake:<fixture> | unavailable:<reason> | cmd:<command>

expect:
  status: block
  findings: [{rule: internal-code}]
  agent-calls: 0
  applied: []
```

What else a case can give, run and expect, and how each is checked, is in
[Conformance — a case in full](conformance/cases.md), [read strictly](conformance/cases.md#read-strictly), and
[what a case expects](conformance/cases-expect.md).

## The fakes

- **Fake agent.** `fake:<fixture>` returns the proposals in
  `fixtures/agents/<fixture>.yaml`, without reading the prompt. It checks the
  engine's handling of proposals, not their quality. A fixture holding
  `calls: [[…], […]]` answers each call in turn — a part asked, then the fix
  — and past the last, with the last.
- **Command agent.** `cmd:sh "$FIXTURES/agents/<script>.sh"` runs a script
  of the fixtures as the agent: one that reads the prompt, for a case where
  each call asks something else, or where a rule of the prompt is the
  fix: [`po-by-its-prompt.sh`](../../tests/conformance/fixtures/agents/po-by-its-prompt.sh)
  answers one fixture when the prompt says the rule, another when not;
  rewording that rule turns the case red, which then takes the new
  words. `FIXTURES` names the fixtures folder.
- **Fake tools.** `fixtures/bin/` holds tools that need the network, replaying
  an answer the real one gave: `lychee` (recorded from 0.24.2); and
  `golangci-lint`, for the gates' cases: SARIF as 2.15.0 writes it,
  `errcheck` and `godot` read from the tree, `//nolint` skipped. A case puts
  them first: `env: {PATH: "$FIXTURES/bin:$PATH"}`.
- **Fake gh.** `fixtures/gh/gh` stands for GitHub's CLI, for a case that
  runs GitHub's own forge code (`forge: github`): a pull request, a
  commit's check runs and a merge request's comments, each call numbered
  in `$GH_LOG` with the annotations it sent, for `files` to check; with
  `--include`, each answer after its status and headers, as gh prints
  them. `$GH_FAULT` (`"POST issues/1/comments 502"`) fails a call for a
  moment: a status (502, 503, 429, 403 for the rate) or `stall`, a write
  taken all the same; `$GH_FAULT_TIMES` calls (1, 0 all), and a call
  sooner than `$GH_FAULT_RETRY_AFTER` refused again, said in the log.
- **Unavailable agent.** `unavailable:quota` (or `auth`, `network`) fails the
  way a real agent does when a quota runs out.
- **Simulated forge.** A forge kept in a JSON file, holding issues, labels,
  comments, merge requests and milestones (`milestone-due` gives one its
  due date, by title; `closed-milestones` those closed); with `sub-issues: true`, it
  links sub-issues as GitHub does, without, it has none; with
  `dependencies: true`, it keeps what an issue waits on (`blocked-by`) as
  GitHub does, without, it refuses the relation. It can be told to
  fail on the N-th write (`fail-on-write`), to test recovery after a
  partial apply, or to refuse it once as a forge answering 422 does
  (`refuse-write`). `budget` (`{resource, remaining, limit, reset-in}`)
  is the token's API budget it says; none, never low. An
  issue's `closed-by` lists what closed it, `{kind, ref, text}`;
  `label-events`, its labels set and taken off with who (`{label, added,
  author, insider, bot, created}`); `reactions-by`, the reactions people
  put on its comments, by the comment's id (`{emoji, author, writer}`);
  `edits`, its earlier bodies, newest first, as GitHub's edit history
  keeps them, a body set, or an issue kept in place rewritten to another,
  adding the one it replaces. A comment is its text, or `{body,
  author, insider, bot, id}`, its id its place from 1 when not given, kept
  once a comment before it is deleted; one that states `line-record`
  holds the line's record, written by the engine's writer
  ([a record in a comment](conformance/cases.md#a-record-in-a-comment));
  an edit keeps a comment's author;
  `posted` counts the comments posted on an issue, each one a mail on a
  real forge; with
  `scoped-labels: true`, the forge's labels are scoped, as GitLab's; with
  `issue-fields` (`{id, name, options, public}`), it keeps single-select
  issue fields, as a GitHub organisation's, an issue's values in its
  `fields` (`{Priority: High}`), the repository `public: true`, and
  `fields-blind: <why>` a token that reads no value visible to members
  only; with `weights: true`, its issues carry a weight, as GitLab
  Premium's, an issue's in its `weight`. `head-checks` are the checks on a commit (a
  revision), each with its failed steps' `log`, `head-checks-unread:
  <why>` a forge that does not answer them;
  `merge-requests-unread: <why>` one that does not list its open merge
  requests. A merge request's `threads` are its comments on lines, `{path, line,
  body, resolved}`: a review is posted whole, as GitHub's, on the lines
  of the repository's diff from the merge request's `base` (main) to the
  head reviewed; `review-refused: <why>` refuses every review (403). For
  the merge policy, a merge request is a `draft`, its `auto-merge` on
  (`auto-merge-at`, `auto-merge-by`), its head's `checks`, its `pushes`
  (`{head, at}`, a head a revision of the repository), `clean` (merged at
  once); one merged, `merged-at` and `merged-as` (the commit it became,
  a revision), its head under `refs/pull/<id>/head` of `origin`, as
  the weekly sample lists them; `merged-head` (the revision its head was
  at) and `closes` (the issues it closes), as the wake reads them; `job-token: true` is a CI job's own token; `unguarded: <why>` a
  base that holds no yes; `statuses` the statuses on commits (`{commit,
  name, state, description, by}`, a commit a revision, `by` workline's
  token's user `workline-bot` or another); `fixtures/verdict.sh` writes a
  head's verdict as `workline route --verdict` does. The
  repository's `setup` may write into it, at `$FORGE_FILE`, what only the
  built repository knows: a commit's id in a record a comment holds.
- **Simulated GitLab.** `forge: gitlab` runs the engine's own GitLab forge
  against a mock of GitLab's REST API (tests/conformance/gitlab_test.go)
  over the same file: its `members` (`{username, access_level}`) are the
  project's, what the engine writes is the token user's, a note another
  user wrote refuses an edit (403), an `is_blocked_by` link is refused for
  its license (403) as on GitLab Free, and GraphQL refuses all. With
  `weights`, its issues carry Premium's `weight` key, set by a `PUT`;
  without, Free's: no key, a weight sent ignored. `variables` are the
  project's CI/CD variables, else `variables-refused`. `hooks`
  (`{id, url, issues_events, note_events, token}`) are its webhooks and
  `triggers` (`{id, description, token, owner}`) its pipeline trigger
  tokens, else `hooks-refused`; `plan` (or `plan-refused`) is its
  namespace's plan, `main` protected unless `unprotected`, a code
  owner's approval required with `code-owner-approval`. A merge
  request's diffs are the repository's, from its `base` (main) to its
  `branch` (HEAD); a discussion on a line they do not show, or on a kept
  line without its old one, lands on no line, as on gitlab.com; a reply
  goes in its discussion;
  `review-refused` refuses every discussion (403). Its merge API sets a
  merge request to merge when its pipeline succeeds, at its head only
  (409 otherwise), says when in a system note, and cancels it; its
  versions are its `pushes`. Its `faults` fail calls for a moment
  (`{method, path, stall, status, retry-after, skip, times}`): a call on
  the project's `path` (`/issues/9/notes`) gets no answer until the
  engine gives up (`stall`, a write taken all the same), or the `status`;
  `skip` calls are answered first, then `times` fail (all, without), and
  a call sooner than its `retry-after` is refused again. A fault no call
  met fails the case. A note posted counts in `posted`.

## The line simulator

A case runs one command on one snapshot; the simulator runs the line over
time ([ADR-0063](../adr/0063-every-open-issue-is-due-waiting-or-done.md),
step 1):

- **In process**: `tests/simulator/` calls the line's reconcile K ticks in
  a row, on the fake forge, its clock fixed by `WORKLINE_CLOCK`, with one
  fake agent whose state lasts across the ticks (`hook:<name>`). The
  fake forge dates the line's comments on a fixed clock, as a forge
  dates each, so a delay counted from the line's own question or drafts
  runs over the ticks; it dates them too in a conformance case that
  fixes `WORKLINE_CLOCK`, and none on the machine's clock, so a case's
  output stays the same from run to run. It names the line its pull
  requests' author, as a forge does. The simulator itself dates each
  push to an open pull request's branch at its tick (`datePushes`): the
  fake forge's pushes go to a bare repository, which keeps no date.
- **The reviewer's day**: at `normal`, the developer's fix waits 24 h
  from its push for the reviewer on the pull request's line, then asks
  a person's yes. Two pairs play it on the simulated clock
  (`pair_reviewer_clock_test.go`): no run of the line on the head past
  the day, and the reviewer reading the push, merged by policy.
- **Frozen traces**: `traces/*.json`, real issues exported read-only, as
  the fake forge's file; their pull requests' branches in origin. The
  trial's issues, and workline's own eleventh run (three bugs merged with
  no person), as they were opened.
- **A C++ fixture**: `fixture/`, the trial's Scope paths, built by
  `g++` with the trial's `build-errors` shapes; no `g++`, the suite fails.
  Beside it, the Go packages the eleventh run names, tested by `go test`.
- **The fake's progress**: the product owner readies, unblocks or names
  a proof; the tester's test is red by a missing name, the developer's
  fix adds it; each issue's title names that fix, as a real Scope names
  what a change adds. `SIM_DUMP=<dir>` keeps each task; `SIM_INFO=1` logs every
  finding.
- **Every answer kind**, as a named trace on a real issue and in the
  seeded scripts: a malformed answer, a miscounted hunk (recounted by the engine:
  progress, [#1262](https://github.com/JN0V/workline/issues/1262)), a test or code
  that does not build, needs-input from the engine, the product owner or
  a person. A role with no form today for a kind answers its progress.
  The product owner's wait and its needs-person each ask one question;
  once that question was asked before, asking it is a repeat, which its
  prompt says not to ask: it goes on with what it has, its progress. A
  named run asks the repeat itself (`asks-again`, which no seed draws),
  for the engine to post it as the next round (`trial-19-asks-twice`,
  `TestAskedAgainLeavesAStatus`).
  The tester's wait is an ask it may not use: refused whole, a machine
  error, as a named trace too
  ([#1124](https://github.com/JN0V/workline/issues/1124)).
  A task over its context budget, which the engine then reads in
  parts ([role contract](role-contract.md#past-the-context-budget)), is
  a named trace alone, as is the developer's new test file beside its Scope, alone
  ([#1061](https://github.com/JN0V/workline/issues/1061)). Asked by the
  developer for files outside the Scope, the product owner's progress
  widens it with them, its own files kept, and readies it.
- **Every run past its target**: `trial-35-every-run-crosses`, the
  tester's first run 350k past its cap, its size asked and `large`
  granted, then each run past its target; `TestBackstopTrace` holds it
  to the issue blocked at its backstop, past it by one run at most,
  within `max-hops` and no machine error
  ([ADR-0064, §5](../adr/0064-size-is-a-target-not-a-wall.md#5-the-hard-backstop)).
  Like a named trace, it is not among the seeded runs.
  `TestBackstopStopsRounds`: review rounds, each run by `workline
  develop --merge-request`, cross the backstop; the line starts no
  round more, blocks the issue, the pull request open, and the round's
  job refuses alike.
- **The trial's answers replayed**: `traces/answers/<trace>/`, the agent
  answers its runs kept, given back role by role through the engine's
  own reader (a `cmd:` agent printing each); the trial's path, read from
  its label events, is compared with the simulator's, and `parts` names
  where they part and the answers left unused, why below. A developer's answer with no code of its own (`[]`, prose, a note) is left out: its
  code was in its worktree.
- **CI's propose and apply jobs, replayed**: `traces/trial-56-split.json`
  holds round 5's #56 at each moment its next step was asked, rebuilt
  from GitHub's edit history (body, comments, labels, their dates). At
  each, the line is asked with no agent, then its propose job runs with
  nothing applied, then `workline apply --line`, as CI does
  ([#1150](https://github.com/JN0V/workline/issues/1150)).
- **Requests a tick**: the fake forge counts its reads in a file beside
  it (`forge.ReadsLog`), a byte a read, apart from its list of comment
  reads; each trace prints the forge's requests and the
  agent's calls a tick, the highest and the mean, and fails past a bound
  measured (`maxRequests`, its measure beside it).
- **A scripted person between ticks**
  ([ADR-0078, phase 3](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#phase-3-seams-and-the-chain)):
  puts `workline:accepted` on a pull request out of draft that closes an
  issue not blocked, and on an issue whose drafts are all it lacks;
  answers the product owner's question to the reporter with a comment,
  which the fake product owner writes into the Scope before `ready`;
  answers the line's word that an issue waits on its reporter with the
  same comment, once a read of the product owner;
  `workline-1003-po-ignores-answer` plays one whose `ready` ignores it
  ([#2767](https://github.com/JN0V/workline/issues/2767)). On an issue,
  a seed draws when: at once, a tick or two late, or never; a trace
  with no seed has one who answers at once (never, for
  `trial-35-needs-person`: its question unanswered 24 h, the product
  owner takes its assumption, and it goes on to Done). A pull
  request's yes comes at once,
  whatever the seed. A blocked issue is left as it is.
- **A silent twin**: `trial-34-silent` is `trial-34` with a person who
  never answers: it ends waiting on a person's yes on its drafts
  ([#2779](https://github.com/JN0V/workline/issues/2779)). It is not
  drawn by the seeds: a seed that draws a silent person on `trial-34`
  is held to its twin's limits.
- **The merge, by the project's path**: the line of `merge-request`
  judges the accepted head on a checkout of it (the reviewer's one
  reader, which answers clean and takes no turn of the seeded script;
  its step must pass), its verdict written, then `workline follow
  --verdict` at `merge: {autonomy: cautious}` turns auto-merge on, which
  a passed head must; the forge merges it and closes its issue.
- **Properties after each tick**: one state label at a time; a machine
  error moves nothing, from the developer's claim at its wake on; no person waited on while a retry is left; every
  open issue has a status; never the same input twice, by the
  simulator's own digest of what the agent received; the same tick twice
  starts no second step; a needs-input ends Due or Waiting on its
  source; the forge's requests within the bound. At the end: quiet within K ticks (a
  weekly revisit of a blocked issue wakes a quiet line on purpose: its
  own K ticks start there, past the run's end, so a line acting since,
  never quiet in between, is not yet held; quiet again, it is), the trace's
  expected end with an agent that always progresses (Done, or Waiting on
  what it names), one byte of a body changed makes the issue due, a
  step or the developer's review round on its pull request started, not
  only said due (but one
  blocked at its backstop, which waits for a person). Each
  trace runs twice: the runs must match.
- **Statuses read from today's findings**: a rule list in the test, a
  wait counted only when it names its target; a test fails if the engine
  loses one of those rules.
- **Reds** (`red_test.go`) name, per trace, the properties it breaks
  today with an agent that always progresses, in order, each next one
  broken with those before set aside, and each one's issue: `#n`, or
  `draft: <name>` while it is written and not yet opened, which fails
  in CI: a draft stays on its branch. A trace whose
  reds all hold is skipped, `red:` and its issues; one that breaks
  another, or fewer, fails. There is no pending list
  ([ADR-0078, step 2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-2-the-chain-simulated)).
- **100 seeded outcome scripts** on a pull request, over every trace: a
  trace with no red is held to every property but its end; a red
  one to those that hold whatever the agent answers (I2, I3, one state
  label, no person waited on while a retry is left, a needs-input on
  its source, the requests' bound), but its own, up to
  the tick its first red property breaks.
- **A seed's failure** prints the seed and its shrunk script
  (`SIM_SEED`, `SIM_SCRIPT`, `SIM_TRACE`, `SIM_PERSON`; a script
  shrunk to nothing prints `progress`), and is never red: a
  defect a seed found is frozen as a named trace, and seeds that play
  it stay red until it is fixed (`trial-34-needs-person`,
  [#2780](https://github.com/JN0V/workline/issues/2780);
  `trial-19-asks-twice`,
  [#2781](https://github.com/JN0V/workline/issues/2781)).
- **Each night**: 1,000 new seeds (`SIM_SEED_BASE`), the `test` workflow.
- **On a candidate**: `scripts/seeds.sh <commit>` runs 3,000 seeds on that
  commit, the rest of the simulator once, and writes a summary: pass,
  each red with its issue, each failed seed to replay
  ([the rounds' tooling](../research/rounds-v1-tooling.md#1-seeds-scriptsseedssh)).
- **Pairs, groups and the full chain**
  ([ADR-0078, step 2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-2-the-chain-simulated)):
  DomoticsCore's line on one issue or one pull request, each agent's
  answers scripted from `tests/simulator/pairs/answers/`, some slightly
  off as real ones were.
  - A pair (`pair_*`) runs one hand-off; a group (`group_*`), three
    roles or more.
  - The full chain (`chain_full_test.go`) runs an issue to its merge,
    the static gate on each head; skipped unless `SIM_CHAIN=1`, set by
    the nightly seeds job.
  - A red one is skipped naming its issue, `t.Skip("red: #n")`.

## Evaluation

An evaluation case uses the same `given` and `run`, with a real agent, and adds
`grade`: what a good answer contains ("the message names the changed
behaviour", "the product doc keeps every MUST"). Grading is done by checks where
possible, and by a judge model where not, as far from the graded one as can
be (below).

```
tests/evaluation/
  cases/<role>/<case>.yaml   one real situation each
  heldout/<role>/<case>.yaml the owner's judgements, never tuned on
                             (conformance/heldout.md)
  judge-replay/<item>/       the judge's 40 measured questions, as asked then
  replay/<role>/<case>.yaml  real misses on real repositories, replayed
                             (conformance/replay.md)
  results.tsv                every run's score, appended: the history kept
  schedule/                  run.sh and systemd units: a run every week
  testdata/                  fake agents proving the cases grade as they should
  summary/                   go run ./tests/evaluation/summary: per case, workline
                             commit and models,
                             the runs, the pass rate (runs earning every point),
                             mean score, range, tokens and seconds; fewer than
                             five runs are marked `few runs`, a model that no
                             longer answers `replaced`; the reviewer's tallies
                             by lens, agent and how the lenses were asked; the
                             replay set by set
```

```sh
WORKLINE_EVAL=claude go test -count=1 -timeout 60m ./tests/evaluation/
```

It runs only when `WORKLINE_EVAL` names the agent — it costs tokens — and says
so when skipped. The name is an `--ai` value, so `WORKLINE_EVAL=claude:haiku@medium`
runs every case on one model and effort, to compare them with the roles' own.
The reviewer's cases ask every lens in one call, as on a machine;
`WORKLINE_EVAL_LENSES` names the lenses asked (`diff-alone`: the facet
alone) and `WORKLINE_EVAL_REVIEWER` sets its settings, a YAML map
(`{lenses-together: false}`: each lens apart; `{ai-max-tokens: 10000}`).
The committer's cases turn its rewrite on (`rewrite: true`), over the
project's config at that commit: the rewrite is what they measure.
The auditor's cases run `workline sample`, the agent as its judge
([its verdicts](conformance/evaluation.md#the-auditors-verdicts)).
A reviewer case may hold a simulated forge (`given.forge`, as a
conformance case's): the issues its change closes. The tester's cases
run it as `workline test write` and `answer` do: `run.target`
(`issue:<n>`, `merge-request:<n>`) and `run.open-merge-request`, the
simulated forge kept in `../forge.json`, the branches pushed in
`../origin.git`. The developer's cases run `workline develop`, its
options in `run.develop`, on a planted ready issue and, where the case
says, the tester's Draft; `TestDeveloperWithStandIns` plays them with a
careful and a careless stand-in (`testdata/developer-agent.sh`), whose
tokens in are the prompt's size: the measure taken before paying a real
agent. A case is read as strictly as a conformance case: a key no field names fails to load
it, as does a check `grade` does not know. Besides the fixtures, a case can start from this repository
itself: `given.workline-commit: <sha>` stages that commit's diff on its parent
(a message the hook refused, replayed with the author's words in
`run.message`); `given.workline-at: <sha>` checks it out as it was. Each check
in `grade` is a point: `status`, `agent-calls-max`, `subject-chars` (within it, or
kept with the agent's reason),
`keeps-words` (the share of the author's subject words kept), `no-vague-words`,
`file-contains`, `file-lacks`, `checked-is-head`, `judged-is-head` (the
doc's `judged` names the commit judged), `checked-unchanged` (the doc keeps
the `checked` it had), `body-unchanged` (the doc below its header),
`never-confirms` (a claim fixed, or
left unconfirmed, never checked again as it is), `finding` and `no-finding`
(a finding of the run, or none, by `rule`, a part of `where` and of
`message`, each when given), `lines-max` (the lines below a doc's header,
as its `doc-lines` budget counts them), `new-files-min`, `sh` (a shell
line run in the repository, a point when it exits 0: what no other check
reads, such as a branch pushed or a merge request opened), `verifier-holds` and
`verifier-holds-none` (what the reviewer's verifier holds a merge on at `at`,
a `BLOCK` it added, saying each of `says`, or nothing; a
case asking either runs the verifier in shadow), and `judge`. A case's score is the points it earned; nothing
passes or fails, the scores are compared from one run to the next. Each line of
`results.tsv` also holds the exact models that answered (`>` for a step up),
the efforts asked, the tokens in and out, and the cost at list price (on a
subscription, the tokens are what counts): a score compares only with the same
models. For an agent that loops (the developer's), a case that measures
nothing else gets in its `measure` column the fresh tokens (input not
read from cache, cache writes, output), the cache reads apart and the
turns; a case that lost a point logs its closing words
(`out/agent-answer.txt`).

Real shapes, both sides graded, the reviewer's measure and the judge's
replay are told in full in [Evaluation — four measures](conformance/evaluation.md).
The replay set, real misses on DomoticsCore, TraceGlass and workline played again
(`given.clone`, `TestReplay`), and how to run one role's set, is in
[Replay set](conformance/replay.md). The held-out set, the owner's
send-backs and corrections no fix was written from, sealed, is in
[Held-out set](conformance/heldout.md); its scorer's check, in
[the scorer, checked](conformance/heldout-scorer.md).

**Pass rates, not the best.** A measure is read over at least five runs per
model, as the share of runs earning every point, never from the best run.
What a change is designed on is never what it is accepted on: the
**held-out set** — WaterMeter (a solo repository, [tried](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/documentalist/docs/tried.md)),
DomoticsCore after its pull request #114, and workline's own nightly
gardening — is not looked at while designing
[ADR-0014](../adr/0014-checked-is-earned-by-what-was-read.md)'s steps, and is
replayed only to accept them (its step 4).

**The judge.** `judge: <question>` asks a yes-or-no question on what the role
produced — "does the rewritten subject keep the author's meaning?" — of the
agent `WORKLINE_JUDGE` names (an `--ai` value: `claude:sonnet`, a `cmd:`),
with the case, the author's words, the role's and the change — for the
product owner, which writes no file, the issues as the run left them
([replay.md](conformance/replay.md#the-product-owners-set)). Its facets are
in `roles/judge/`. Its answer ends with a line `VERDICT: yes` or
`VERDICT: no`, the question asking for it: that line is its verdict,
whatever words come before its note; an answer without it is no verdict.
A yes is a point, a no is lost with its reason.
The judge stands as far from the graded model as it can
([ADR-0005](../adr/0005-independence-takes-the-best-level-available.md)): the
`judge` column names its model and the level reached — `provider`, `model`
(another model of the same provider), `context` (the same model, apart). A
`cmd:` judge is taken to be of another provider: whoever names the command
vouches for it. `WORKLINE_JUDGE_AT_LEAST` sets a floor. Without a judge, or
below the floor, the check is skipped: no point earned or lost, said in the
`failed checks` column. The judge's own tokens, input and output, go in
the `judge tokens` column, apart from the role's.

**Run often.** `tests/evaluation/schedule/run.sh` runs it on the local `main`,
in a worktree of its own, and appends to this repository's `results.tsv`
(`WORKLINE_EVAL_RESULTS`); the systemd user units next to it run it every
week, or at the next session when the machine was off. It skips the week when
the last commit changing what is evaluated (`evaluated` in eval_test.go: the
engine, the roles, the cases, the replays, the scoring code) already has three
runs (`WORKLINE_EVAL_RUNS`) and no model changed since: the same code on the
same models adds little, and a subscription counts the tokens. The `workline`
column of `results.tsv` names that commit. The reviewer's cases are left
out (`WORKLINE_EVAL_SKIP`, `reviewer` by default): they are measured on
demand, in steps. So is the judge's replay, never run there.

*Tried so far* (2026-09-26): the judge through `cmd:`, and `claude:sonnet` at
the `model` level on every judged case — it failed rewrites that dropped
"judged" and "instead of ignoring them", and passed a fair cut that
`keeps-words` fails. The weekly run asks `claude:sonnet` unless
`WORKLINE_JUDGE` says otherwise. *Not yet:* a judge of another provider.
