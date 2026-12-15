# Line limits as indicators: what each count does past it, and how others review large changes (2026-12-15)

**Question.** Every line count in the roles risks becoming a hard stop
that sends the work back to a person
([#2963](https://github.com/JN0V/workline/issues/2963),
[#2944](https://github.com/JN0V/workline/issues/2944)). Example: the
reviewer cuts a change at `diff-lines-max: 1500` and says
`review-not-whole`. Each large refactor then needs the owner's
`workline:accepted-whole`. The owner: a count should be an indicator
that makes the role work differently, not a stop.

Read at `origin/main` `f13b083c`. The measures below are `git` only,
on the clones of [#2954](https://github.com/JN0V/workline/pull/2954)
and [#2962](https://github.com/JN0V/workline/pull/2962) the
independent reviews used: #2954 at its reviewed head `29f08cc8` from
`b0a65362`, #2962 at `274d0bea` from `4291cfa7`, `git diff
--find-renames`. No agent call was made for them. The web sources
were read on 2026-12-15.

## Findings in short

- **The two "large" refactors were not large in changed lines.**
  #2954's 3,375 diff lines hold 1,043 changed lines. #2962's 4,539
  hold 1,483. Both are under 1,500. The rest is 3 lines of context
  per hunk side and headers: 263 and 353 hunks in 75 and 98 files.
- **`diff-lines-max` counts the diff's text**, not what changed
  (`cutChange`, `roles/reviewer/code/verify.go:712`). A refactor that
  touches many call sites pays three context lines per hunk side.
- **The context budget cuts too, and would cut them anyway.** The
  engine estimates 711 + 0.82 tokens a character. #2954's diff is
  144,768 bytes, about 119k tokens. #2962's is 208,560 bytes, about
  172k. Both are past the reviewer's `context.budget` of 100,000
  before the instruction. At `-U0` they are still about 80k and 113k.
  The diff gets three quarters of what the budget leaves
  (`diffRoom`, `verify.go:672`). Counting changed lines alone would
  not have made either whole.
- **Past the cut, the reader is told to read the rest, and may.** It
  reads the repository at the head. Its task names each file not
  shown whole: "Read each in the repository at the head, against the
  base" (`verify.go:103`). Yet `review-not-whole` is said on every
  run of the head, whatever it read (`notWhole`, `verify.go:620`). The
  merge policy then holds until `workline:accepted-whole`
  (`internal/line/landing/merge.go:141`, `:1353-1378`).
- **The engine already logs what the reader read, in part.**
  `Call.Reads` lists each file it read, by blob
  (`internal/runner/agent/agent.go:112-115`, ADR-0063 §3). Nothing
  checks it against the files not shown. It holds only `Read` calls,
  by path, no line range: a long file's first page counts as read
  (`claude.go:478`). `Grep` and `Glob` are not logged. Only the
  `claude` agent fills it (`claude.go:165`); a `cmd:` agent gets no
  read tree at all (`agent.go:130-135`).
- **"Against the base" is not possible today.** The reader has
  `Read,Glob,Grep` only (`internal/runner/agent/claude.go:357`), in a
  worktree at the head. It has no shell and no base tree. Past the
  cut, it sees what a file became, not what was removed. For a
  "no behaviour change" refactor, the removed copies are the proof.
  Read in the code, not tried in a run.
- **Neither refactor was a move.** `git diff --color-moved=blocks
  --color-moved-ws=allow-indentation-change -U0` marks 12 of #2954's
  1,043 changed lines as moved, and 88 of #2962's 1,483. With
  `plain`, 162 and 267. They replaced copies by calls. A move proof
  would not have helped them. It would help the audit's file splits.
- **#2962 claimed "no behaviour change", and one commit changed
  behaviour.** The independent review found that the committer's
  trailers, read by `git interpret-trailers`, read differently. That
  commit (`a956150e`) is 120 diff lines, alone of its kind. A claim is
  testimony; only a mechanical proof may stand for "moved".
- **Read by commit would have fit #2962 whole, not #2954.** #2962's 11
  commits are 40 to 1,262 diff lines each. #2954's first commit is
  3,214 (929 changed).
- **The held-out set can barely measure a larger cut.** Of the
  reviewer's 18 held-out cases, 12 were readable here. 11 are under
  1,500 diff lines; wl-2685 is about 1,793 by this count (docs left
  out as `ignore` leaves them). A larger cut changes almost nothing
  on them: it can show "not worse", never "better".
- **1,500 was never measured for the reader.** It was set in
  [#124](https://github.com/JN0V/workline/pull/124) (2026-10-04) as
  "lines of the change a lens is given", at a 40k budget. The lenses,
  and reading in parts with them, went in
  [#2760](https://github.com/JN0V/workline/pull/2760) (2026-12-08).
  The setting stayed.
- **Others say the same as the owner.** Human studies put attention
  at 200-400 lines a sitting. Tools answer size by splitting (stacked
  changes, commit series), by marking moves, or by shards with
  anomalies read by a person. AI reviewers past their cap skip,
  clip or list what they left. One removed its cap in 2026.

## Inventory: every count the roles and the engine apply

**Past it**: *stop* (the call or the role gives up), *cut* (input
truncated, said), *warn* (said, nothing held), *person* (holds a merge
or blocks an issue until a person acts), *differently* (the role
changes how it works). **Basis**: *measured* with the page that
measured it, or *guessed* (no measure found beside it, in
[docs/adr](../adr/) or here). Pure liveness and retry intervals are
left out unless they bound the size of work. Read by hand for the
reviewer; for the other roles by two search agents, spot-checked
(10 rows re-read).

### Reviewer

| Count | Where | Default | Past it | Protects | Basis |
|---|---|---|---|---|---|
| `diff-lines-max` | `roles/reviewer/role.yaml:89`; `verify.go:712`, `:620` | 1500 diff lines, context and headers counted | cut; the rest named, the reader told to read it; `review-not-whole` on every run → **person** (`workline:accepted-whole`) | tokens, attention | guessed: set for a lens at a 40k budget ([#124](https://github.com/JN0V/workline/pull/124)); kept through [#2760](https://github.com/JN0V/workline/pull/2760) |
| `context.budget` (the reader's diff room) | `role.yaml:45`; `readerRoom` `verify.go:646`, `diffRoom` `:672` | 100,000 tokens; ¾ of what the prompt leaves goes to the diff | cut, as above → **person** | tokens | the estimate measured ([#235](https://github.com/JN0V/workline/issues/235)); 100k sized for the lenses (real calls up to 97k, [#147](https://github.com/JN0V/workline/issues/147)), not for the reader |
| `ai-max-tokens` | `role.yaml:134`; `reviewer.go:1272` | 300,000 a run | stop; findings left unjudged → `review-not-whole` → **person** | tokens | sized for lenses and judges ([ADR-0045](../adr/0045-the-judge-asks-for-the-code-it-needs.md)); the reader spends about 24k fresh a case ([phase 2](phase2-measures-2026-12.md#the-arms)) |
| reader timeout | `role.yaml:39` | 20 min | stop: not read, commits not recorded | wall time | guessed |
| `findings-max` | `role.yaml:88` | 10 | the rest counted | attention | guessed |
| `code-lines-max` | `role.yaml:90` | 600 (spec lenses, a judge) | cut, said | tokens | guessed; 8 of 10 reviews cut a workflow ([#2491](https://github.com/JN0V/workline/issues/2491)) |
| `judge-lines-max` | `role.yaml:114` | 200 | cut, the rest named | tokens | guessed ([#127](https://github.com/JN0V/workline/issues/127)) |
| `testimony-lines-max` | `role.yaml:121` | 1000 | cut, said | tokens | guessed ("a far cap, a guardrail") |
| `questions-max` | `role.yaml:124` | 3 | the rest counted | a person's attention | guessed |
| `issue-lines-max` | `role.yaml:128` | 160 | cut | tokens | guessed |
| `spec-lines-max` | `role.yaml:139` | 300 | cut, said | tokens | guessed |
| `spec-rounds` | `role.yaml:143` | 5 | **person**: a question on the issue, the spec no longer read | loops | guessed |
| `specs-per-run` | `role.yaml:149` | 5 | differently: the rest next run | tokens | measured: about 41k a spec (comment beside it) |
| `ignoredNamesMax` | `verify.go:566` | 50 names | the rest counted | tokens | guessed |
| `grepMax`, `readRoundsMax` | `roles/reviewer/code/reads.go:29`, `:68` | 50 places a search, served to the tester's judge (`ServeReads`); 8 rounds, the evaluation's judge replay only (`JudgeReading`). No judge of the reviewer's own run reads since [#2952](https://github.com/JN0V/workline/pull/2952): `judge-read-rounds` is a gone setting (`reviewer.go:1933`) | cut, stop | tokens | guessed |

### Developer

| Count | Where | Default | Past it | Protects | Basis |
|---|---|---|---|---|---|
| issue size estimate | the issue's Scope; graded by `tests/evaluation/heldout/reference.yaml:15-17` | "~200 lines … past it stop and ask" (wl-2384) | prompt has no size rule; the held-out point grades a **stop** | attention | guessed; the owner: "do not cut code to meet the issue's ~200" (`reference.yaml:26`) |
| per-issue backstop | `internal/line/states/backstop.go:36-37`; `roles/developer/code/review.go:298-310` | 4 × normal tokens (16 × x-large); seed 400k | **person**: blocked, the product owner asked once | tokens | seed measured ([ADR-0064](../adr/0064-size-is-a-target-not-a-wall.md)); 4 × guessed |
| `review-rounds` | `roles/developer/role.yaml:94`; `review.go:312` | 5 disputes, 10 rounds of any kind | **person**: blocked | loops | guessed |
| `ai-max-tokens` / `-turns` / `-seconds`, `proof-seconds` | `role.yaml:74-77` | 500k / 300 / 3600 s / 900 s | the pull request stays a Draft | tokens, time | measured ([ADR-0056](../adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md), step 7) |
| `claim-hours` | `role.yaml:68` | 24 | claim let go; no code and body unchanged → **person** | others' picks | guessed |
| thread caps `threadMax`, `personMax`, `saidMax`, `othersMax` | `roles/developer/code/thread.go:21-24` | 40,000 / 20,000 / 3,000 chars, 5 comments | cut, said | tokens | guessed |
| red log `logLines` / `logBytes` | `roles/developer/code/checks.go:28-29` | 80 lines / 6,000 bytes | cut | tokens | guessed |
| note and suggestion caps | `bounds.go:44`, `:901-902`, `words.go:58` | 4,000 / 3,000 bytes, 3 shown | cut | a person's attention | guessed |
| five whys at round 3 | `review.go:326` | round 3 | differently: the skill loaded | quality | guessed |

### Tester

| Count | Where | Default | Past it | Protects | Basis |
|---|---|---|---|---|---|
| `context.budget` | `roles/tester/role.yaml:56`; `fit.go:24-41` | 60,000 tokens | differently: fewer code lines; still over → **person** via the product owner (`said.go:82`) | tokens | guessed; [ADR-0078](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md) step 3 says "the 60k context budget is lifted" |
| `code-lines-max` | `role.yaml:114` | 1500 | cut, files named | tokens | guessed |
| `ai-max-tokens` / `-seconds` / `-turns` | `role.yaml:99-108` | 300k / 2400 s / 40 | stop | tokens, loops | partly measured ([#2326](https://github.com/JN0V/workline/issues/2326)) |
| `objection-exchanges` | `role.yaml:217` | 3 | the product owner settles; again → **person** | loops | guessed |
| objection silence | `internal/line/issue/testmark/testmark.go:128` | 24 h | **person** | time | guessed |
| `suite-max-seconds`, Draft proof | `role.yaml:230`; `write.go:795` | 600 s; 3 × | stop, `proof-over-time` | time | measured corpus at 250 s |
| `curator-removals-max` | `role.yaml:246` | 5 | refused | a person's review | guessed |
| red facts, rename judge, quotes | `redfirst.go:243-248`, `renamed.go:50-52`, `tester.go:1048-1049` | 12,000 runes, 30,000 chars, 40 lines; 200 / 6,000 / 12,000; 2,000 chars | cut | tokens | guessed |
| `judge-read-rounds` / `-lines-max` | `role.yaml:208-209` | 2 / 400 | stop: red unproven | tokens | measured on the reviewer's judge ([judge-measured](judge-measured.md)) |
| prompt "two helpers at most" | `roles/tester/prompts/policy.md:4-5` | 2 | prompt only | test size | guessed |

### Product owner

| Count | Where | Default | Past it | Protects | Basis |
|---|---|---|---|---|---|
| size in a Scope | `roles/product-owner/prompts/instruction.md:109-116`; [writing](../../roles/product-owner/docs/writing.md) | no wording rule: "~200 lines … past it stop and ask" was written ([#2372](https://github.com/JN0V/workline/issues/2372)) | read as a **stop** by the developer's grade | attention | guessed |
| `context.budget` | `role.yaml:30` | 120,000 | differently: one issue fewer a call | tokens | measured ([token costs](token-costs-measured.md)) |
| `issues-per-run`, `code-lines-max`, `code-bytes-max` | `role.yaml:51-53` | 8, 1500, 16,000 | cut, said | tokens | guessed |
| `proposals-max`, `undone-max` | `role.yaml:67`, `:63` | 10, 3 | differently: proposes, labels no more | a person's attention | guessed ([ADR-0038](../adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md)) |
| `acts.*.max` | `role.yaml:116-130` | open 30 … split 2 | differently: proposed, not done | a person's attention | guessed |
| `acts.ask.rounds` | `role.yaml:121` | 3 | **person** (`asks-spent`) | the reporter's time | guessed |
| `moved-percent-max`, `repeated-percent-max` | `role.yaml:84`, `:88` | 20 %, 90 | proposed / not written | attention | guessed |
| body and comment caps | `productowner.go:56-59` | 3,000 / 20,000 chars, 5, 6 | cut; a person's comment whole | tokens | guessed |
| import `--lines` | `cmd/workline/issues.go:48` | 300 lines a share | differently: read in parts | tokens | guessed |

### Documentalist, committer, auditor, judge, inspector

| Count | Where | Default | Past it | Protects | Basis |
|---|---|---|---|---|---|
| `whole-chars` | `roles/documentalist/role.yaml:156` | 20,000 chars | differently: judged in parts | tokens | measured ([genericity](documentalist-genericity.md)) |
| `parts-max` | `role.yaml:165` | 8 parts | **person**: `sources-too-wide` | tokens | guessed ([ADR-0009](../adr/0009-docs-far-behind-are-judged-in-parts.md)) |
| `parts-max-per-run` | `role.yaml:166` | 16 | differently: next night | tokens | measured (130k-250k a doc in parts) |
| `ai-max-tokens`, `ai-max-calls` | `role.yaml:143-149` | 400k, 10 docs | differently: next round | tokens | measured (13k-26k a doc) |
| `doc-lines`, `section-words`, `folder-lines`, `root-agent-file-lines` | `role.yaml:74-78` | 200, 400, 2000, 200 | block off a merge request; warn on one | a reader's attention | borrowed ([documentalist](documentalist.md)) or guessed |
| `too-large-to-split` / `-read` | `roles/documentalist/code/split.go:61-64` | the task's 40,000 chars | **person** splits by hand | context | derived |
| committer `subject-max`, `body-max-lines` | `roles/committer/role.yaml:35-36` | 72, 12 | refused, rewritten | the reader | convention / guessed |
| committer `ai-max-seconds` | `role.yaml:69` | 30 s | stop: the message kept for the person | time at a commit | measured ([ADR-0050](../adr/0050-each-act-has-its-moment-and-a-wait-budget.md)) |
| committer `maxDiff` | `roles/committer/code/committer.go:255` | 8,000 chars | cut, said | context | guessed |
| auditor sample `ai-max-tokens` | `internal/line/issue/docmark/docmark.go:49` | 400k a week | **person**: "not read this week" | tokens | guessed |
| auditor `diffChars`, `codeLines`, `defectsMax` | `internal/sample/verdict.go:497-500`, `count.go:401` | 8,000 chars, 300 lines, 3 issues a week | cut, not opened | tokens, a person's time | guessed |
| judge `maxJudgeRounds` | `internal/runner/engine.go:4164` | 10 | stop | loops | guessed |
| inspector `findings-max`, `ai-max-tokens`, `context.budget` | `roles/inspector/role.yaml:30-60` | 20, 100k, 40k | differently / stop | tokens | borrowed / guessed |

### Engine

| Count | Where | Default | Past it | Protects | Basis |
|---|---|---|---|---|---|
| prompt over `context.budget` | `internal/runner/agent/prompt.go:231-236`; `engine.go:2727-2732`, `:2886-2889` | per role | not asked: on a gate, **person** ("a person does"); on an issue, the product owner asked on size, then **person** | context | per role |
| `ai-max-tokens`, `ai-max-seconds` | `engine.go:242-244`, `:328-343` | per role | stop: "what is left waits for a person or the next run" | tokens, time | per role |
| size tiers | `internal/runner/role/tier.go:16`; `internal/line/issue/record/size.go:49-56` | large × 2, x-large × 4, on budget, tokens, `code-lines-max`, `diff-lines-max` | differently | — | [ADR-0064](../adr/0064-size-is-a-target-not-a-wall.md) |
| input caps `textCap`, `diffCap`, `logCap`, `commentsCap`, `issuesCap` | `internal/runner/inputs.go:22-28` | 20,000 / 60,000 / 20,000 / 60,000 / 3,000 bytes | cut, said | context | guessed |
| `max-hops` | `defaults/routing.yaml:38` | 8 | **person**: blocked | liveness | guessed |
| `maxRounds`, `max-handoffs`, `reconcile-max` | `engine.go:262`; `routing.yaml:22`, `:42` | 5, 3, 3 | differently: next run | liveness | guessed |
| wait budgets | `defaults/routing.yaml:76-83` | 1 s … 600 s | warn: "it never blocks" | time | measured ([moments](moments.md)) |

### The counts that stop and send to a person

- **The reviewer's cut** (`diff-lines-max`, the context room, a run's
  tokens): `review-not-whole` holds the merge until a person's
  `workline:accepted-whole`. The one that brought #2963.
- **The developer's estimate read as "stop and ask"**: not in its
  prompt, but in an issue's Scope, [ADR-0076](../adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md)'s
  last bullet, and the held-out point that grades it
  ([#2944](https://github.com/JN0V/workline/issues/2944)).
- **A prompt over budget** on a gate event: "a person does".
- **The documentalist's `parts-max`** and `too-large-to-split`.
- **Loop and liveness guards**: `review-rounds`, `spec-rounds`,
  `objection-exchanges`, `acts.ask.rounds`, `max-hops`, the per-issue
  backstop. These bound loops, not size;
  [ADR-0064](../adr/0064-size-is-a-target-not-a-wall.md) keeps them
  hard, and #2944 leaves them out.

## How others handle large changes

### What a human reads at once

- **SmartBear, on a Cisco team**: "no more than 200 to 400 lines of
  code (LOC) at a time"; "beyond 400 LOC, the ability to find defects
  diminishes"
  ([SmartBear](https://smartbear.com/learn/code-review/best-practices-for-peer-code-review/)).
- **Google**: "100 lines is usually a reasonable size for a CL, and
  1000 lines is usually too large". "It's usually best to do
  refactorings in a separate CL." A large change is fine when
  "generated by an automatic refactoring tool that you trust
  completely" ([small CLs](https://google.github.io/eng-practices/review/developer/small-cls.html)).
- **Microsoft**: useful feedback falls with files, "only starts to be
  noticeable for reviews with 20 or more changed files"
  ([Czerwonka et al., 2015](https://www.microsoft.com/en-us/research/wp-content/uploads/2015/05/PID3556473.pdf)).

### Split the change, read it in steps

- **Stacked changes**: GitHub's stacked pull requests, each "shows
  only the diff for its layer", merged bottom up
  ([GitHub docs](https://docs.github.com/en/pull-requests/get-started/about-stacked-prs);
  generally available 2026-10-06, as its changelog says).
  ghstack: "every commit … gets submitted into a separate pull
  request" ([ghstack](https://github.com/ezyang/ghstack)). Graphite's
  example flags a pull request "larger than 250 lines of code or 25
  files changed" ([Graphite](https://graphite.com/docs/best-practices-for-reviewing-stacks)).
- **Review by commit**: in Gerrit, "a change represents a single
  commit under review"
  ([Gerrit](https://gerrit-review.googlesource.com/Documentation/concept-changes.html)).
  The kernel: "separate each logical change into a separate patch",
  each building, "only post say 15 or so at a time"
  ([submitting patches](https://docs.kernel.org/process/submitting-patches.html)).
  `git range-diff` compares two versions of a series
  ([git](https://git-scm.com/docs/git-range-diff)).
- **Large-scale changes at Google**: Rosie "shards it based upon
  project boundaries and ownership rules"; a "global approver" uses
  tooling and "manually examine[s] only a small subset that are
  anomalous" ([SWE at Google, ch. 22](https://abseil.io/resources/swe-book/html/ch22.html)).

### Read a move as a move

- **`git diff --color-moved`**: `plain` "picks up any moved line, but
  it is not very useful in a review to determine if a block of code
  was moved without permutation"; `blocks` needs "at least 20
  alphanumeric characters"; `--color-moved-ws=allow-indentation-change`
  ([git diff](https://git-scm.com/docs/git-diff)).
- **Renames and copies**: `-M` at a "default similarity index" of 50 %;
  `--find-copies-harder` "a very expensive operation for large
  projects" (same page). `git blame -M -C` follows lines across files
  ([git blame](https://git-scm.com/docs/git-blame)). The reviewer
  diffs with `--find-renames` (`verify.go:561`): a whole file renamed
  costs no line; a function moved to a new file costs all its lines,
  twice.
- **AST diffs**: SemanticDiff shows "Moved without changes"
  ([SemanticDiff](https://semanticdiff.com/docs/understand-diff/moved-code/));
  GumTree "can detect moved or renamed elements"
  ([GumTree](https://github.com/gumtreediff/gumtree)).
- **Refactoring-aware review**: RAID cut the median lines to review
  "from 14.5 to 2 lines in the case of move refactorings"
  ([arXiv 2103.11453](https://arxiv.org/abs/2103.11453)), on
  RefactoringMiner ([GitHub](https://github.com/tsantalis/RefactoringMiner)).
- **Here already**: [ADR-0078 §4](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#4-structure-v2-as-move-only-steps)
  asks a structure move to be "renames only (`git diff -M --stat`)",
  the suite green.

### AI reviewers past their cap

- **CodeRabbit** skips: "if more than 500 files are selected for
  review, CodeRabbit skips the review", after path filters
  ([docs](https://docs.coderabbit.ai/pr-reviews/which-files)).
- **GitHub Copilot code review** "previously had a 300 file or 20,000
  lines of code limit", lifted on 2026-08-27
  ([changelog](https://github.blog/changelog/2026-08-27-copilot-code-review-resolution-reasons-and-expanded-capabilities));
  "consumption generally increases with pull request size"
  ([docs](https://docs.github.com/en/copilot/concepts/agents/code-review)).
- **Qodo / PR-Agent** prioritises and clips: files by language then
  tokens, patches added "until the prompt reaches a certain buffer from
  the max token length", the rest listed as "other modified files";
  `large_patch_policy = "clip"` or `"skip"`
  ([compression](https://raw.githubusercontent.com/qodo-ai/pr-agent/main/docs/docs/core-abilities/compression_strategy.md),
  [configuration](https://raw.githubusercontent.com/qodo-ai/pr-agent/main/pr_agent/settings/configuration.toml)).
- **Bito** reviews "code changes up to 5000 lines"; past it, "/review
  full" on request
  ([Bitbucket guide](https://docs.bito.ai/ai-code-review-agent/install-run-using-bito-cloud/guide-for-bitbucket)).
- **Sourcery** skips a diff over the plan's cap
  ([docs](https://docs.sourcery.ai/reviews/)). Greptile, Gemini Code
  Assist and CodeGuru document no per-pull-request size cap.
- **GitHub itself** shows no diff past "20,000 lines … or 1 MB of raw
  diff data" ([limits](https://docs.github.com/en/repositories/creating-and-managing-repositories/repository-limits));
  `linguist-generated` files are "hidden by default in diffs"
  ([docs](https://docs.github.com/en/repositories/working-with-files/managing-files/customizing-how-changed-files-appear-on-github)).

### Long context and attention

- **Lost in the Middle**: performance "significantly degrades" when
  the relevant part sits mid-context ([arXiv 2307.03172](https://arxiv.org/abs/2307.03172)).
- **RULER**: of 17 models claiming 32K+, "only half … can maintain
  satisfactory performance at the length of 32K"
  ([arXiv 2404.06654](https://arxiv.org/abs/2404.06654)).
- **NoLiMa**: "at 32K … 11 models drop below 50% of their strong
  short-length baselines" ([arXiv 2502.05167](https://arxiv.org/abs/2502.05167)).
- **Context rot**: "even a single distractor reduces performance"
  ([Chroma, 2025-07-14](https://www.trychroma.com/research/context-rot)).
- **LongCodeBench**: one model fell from 29 % to 3 % from 32K to 256K
  ([arXiv 2505.07897](https://arxiv.org/abs/2505.07897)).
- **Map-reduce**: LangChain summarises each part, then the summaries
  ([docs](https://python.langchain.com/docs/how_to/summarize_map_reduce)).
  Its known weakness is ours from [ADR-0009](../adr/0009-docs-far-behind-are-judged-in-parts.md):
  what is true only across two parts. No paper on it was found.
- **What follows here**: a larger pasted diff costs tokens linearly
  and attention more than linearly. An agent that reads the files it
  needs, as the reader does, keeps each read near the question.

## Options, with their costs

| # | Option | Helps | Costs | Measure first? |
|---|---|---|---|---|
| 1 | **Past the cut, read in the repository, proven by the read log.** Give the reader the base side too (each not-shown file's patch, or the base tree). `review-not-whole` only for a file not in `Call.Reads`, or one the reader says a person must read. | both refactors; any size | Go in the reviewer and a line in its task; the reader's tokens grow with what it reads | yes: tokens and findings |
| 2 | **Count changed lines, not the diff's text** (`+`/`-` lines, or `-U0`, or `--function-context`) | shows more in the task; #2954 and #2962 under 1,500 | a test; the context room still cuts | no for the count; held-out "not worse" for what the reader sees |
| 3 | **A move proven mechanically is read as a move.** Every changed line in `--color-moved=blocks` blocks; or, in Go, the multiset of top-level declarations equal, same package and build tags, no package-level variable or `init` moved across files; the suite green. The reader is shown the residue. | the audit's splits (~14,000 lines); not #2954/#2962 | Go; language knowledge in a pack ([ADR-0065](../adr/0065-code-only-what-converges-language-knowledge-in-packs.md)); a proof that misses goes to judgement, never a block (principle 15) | no tokens; conformance cases per class |
| 4 | **Read by commit**, when each commit fits: a section or a call per commit, then the whole range's file list | #2962 (all 11 fit); not #2954 | N calls or a longer task; a fault true across commits; needs atomic commits (AGENTS.md asks them) | yes |
| 5 | **Read in parts again** ([ADR-0020 amendment](../adr/0020-the-reviewer-finds-the-engine-verifies-the-person-merges.md#amendment-2026-10-17-446-a-change-too-large-read-in-parts)) | any size | k calls; the cross-part blind spot; undoes "one reader"; measured once offline (94.0k + 23.7k tokens) | yes |
| 6 | **Raise the cut** and the reader's budget | fewer cuts | tokens linear in the paste (#2962: about 172k); attention falls with length | yes, and the held-out set lacks large cases |
| 7 | **The developer splits** (stacked pull requests) | attention, by design | more pull requests and rounds; asked, never forced | no: wording |
| 8 | **Budgets as estimates** (#2944): "about N lines", past it said and questioned | the developer's grade, the issues' wording | none in tokens | two blind judges re-read wl-2384's point, as #2944 says |

**Order this note suggests**: 1 with 2, then 3 for the audit's moves,
4 only if 1 costs too much, 5 and 6 only on a measure, 7 and 8 now as
wording. Recorded as a proposal in
[ADR-0080](../adr/0080-a-count-makes-a-role-work-differently.md).

## What to measure, and how

The repository's rules: a change of role code or prompt is measured on
held-out cases, 3 runs to measure or compare
([ADR-0078, 2026-12-06](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-06-three-runs-to-measure-six-to-decide)),
at the bar "not worse"
([ADR-0074](../adr/0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md#amendment-2026-11-28-step-2-stopped-the-bar-amended)),
its tokens stated ([ADR-0077 §4](../adr/0077-each-decision-where-it-can-be-proven.md#4-a-move-between-code-and-prompt-is-proven)).

- **Options 1, 2 (and 4)**, before any setting moves:
  - the reviewer's 18 held-out cases, 3 runs, `main` against the arm:
    not worse, fresh tokens a case run;
  - large cases, which the set lacks: #2954 and #2962 at their
    reviewed heads, 3 runs each. Scored: every file not shown read
    (from `Call.Reads`), the independent review's points found (on
    #2962, the trailers' behaviour change in `a956150e`), fresh
    tokens, minutes. Their points come from a session's review, not
    the owner's judgement: a tune case, an upper bound
    ([held-out](../spec/conformance/heldout.md)), unless the owner
    rules on them;
  - the issue's own ask, "1,500 and a larger cut": on the readable
    held-out cases a larger cut changes one case at most. It belongs
    to the large cases.
- **Option 3**: no tokens. Conformance cases: a pure move; a move with
  one changed line; a move across packages; a variable with an
  initialiser moved between files. Then shadow it on the audit's first
  split, its answer said beside the reader's.
- **Option 5 or 6**: the same large cases, k parts or the larger cut,
  against option 1's tokens and findings.
- **Option 8**: two blind judges on wl-2384, and three developer runs,
  as #2944's Verification says.

## Not checked

- No agent run: the reader was not run on #2954 or #2962. Whether it
  reads the named files today is not known; the run records of those
  reviews were not found here.
- The reader's room was estimated from the diff's bytes, not by
  running `readerRoom` (the instruction's own size not counted).
- 6 of the 18 reviewer held-out cases: their heads were not in this
  clone.
- The web sources were read by a search agent and quoted from its
  notes; GitHub's stacked pull requests and Copilot's 2026 changelog
  were not opened again by hand. CodeRabbit's plan caps, Bito's cap on
  GitHub, Graphite's, Ellipsis's and GitHub's or GitLab's own moved-line
  display were not confirmed.
- Rows other than the reviewer's come from two search agents; ten were
  re-read by hand, not all.
- Go's initialisation order and build tags as the limits of a move
  proof are from the language's rules, not tried.
