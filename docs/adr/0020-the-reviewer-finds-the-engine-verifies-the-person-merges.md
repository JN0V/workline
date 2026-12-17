# ADR-0020: The reviewer finds, the engine verifies, the person merges

- **Status:** accepted; the code subject built (local, merge request), the
  spec subject on a machine and on the forge (#128); the developer's loop
  to come (roles/reviewer/docs/status.md); amended 2026-10-12: where the
  project sets a merge policy, the person accepts and the forge merges
  ([ADR-0042](0042-the-engine-merges-by-the-projects-policy.md));
  amended 2026-10-17: a change too large for one call read in parts
  (#446); amended 2026-10-19: the lenses that warn read apart from the
  verdict, no lens on a draft, and after ready only what is new, a
  finding judged once
  ([ADR-0050](0050-each-act-has-its-moment-and-a-wait-budget.md));
  amended 2026-10-20: a block looked for on the side of the change it
  was found on (#570); a lens that did not answer owes its commits,
  and `read=all` waits for it (#588); amended 2026-10-21: the commits
  left past five a push read on the other run's turn (#591); a nit on
  no line, nothing asked of what warns
  ([ADR-0051](0051-a-check-sits-where-its-catch-is-worth-its-cost.md))
- **Date:** 2026-10-04
- **Builds on:** ADR-0005 (a judge's independence), ADR-0009 (a question in
  parts), ADR-0011 (the review is on the merge request), ADR-0013 (what was
  judged is not asked again), ADR-0018 (one way in for every role's
  issues), principles 1, 2, 4, 6, 8, 12

## Context

workline's lines check commit messages and docs; nothing reads the code a
change brings. The review is the merge request's (ADR-0011), done by a
person, and a person reading every line of what agents write does not
scale. Issue #87 asks for a reviewer role.

docs/research/code-review.md found that the AI reviewers that hold up split
finding from verifying, let no reviewer merge, and keep what is posted
capped; that a cynical persona changes nothing while asking for concrete
findings and what is missing does; that self-triage by the same model
is common and weak; and that none decides mechanically whether a finding
belongs to the change or was there before — the model says "pre-existing",
or nothing.

Borrowed, credited there: BMAD-METHOD's lenses run apart, its floor on
candidate findings, its verified triage and its bounded rounds; Claude Code
Review's verification step; gh-aw's cap; CodeRabbit's warn before block.

## Decision

**One role, two subjects, two moments.** The `reviewer` reviews code — and,
next, specs — at two moments: on the machine, at the end of development,
before the push; and on the merge request, a safety net.

| | code | spec |
|---|---|---|
| on the machine | `workline review`: base..HEAD (main..HEAD by default), every lens; the findings in the terminal and as JSON, for the author's agent to fix before pushing | `workline review --spec <file>` or `--issue <n>`: every spec lens (amended, #128) |
| on the merge request | the commits not reviewed yet, one lens a push, every lens once when it becomes ready; warns at first | after the product owner refines an issue: `ready` only once no important finding is open |

**The same pipeline in every cell.**

1. **Rules before any AI.** On the comments the change adds: a bug's story
   ("used to", "the bug was", "previously"), a code internal to the project
   (the committer's own list), a comment block too long. They block, but the
   long block, which warns. While they block, no agent is asked: the author
   fixes them first.
   *(Amended 2026-10-20: a rule is read at the level the project's
   `enforce` sets before it holds anything; one set to `warn` is shown and
   never holds the agent, one set to `off` is not said,
   [#550](https://github.com/JN0V/workline/issues/550).)*
2. **Finders.** Each lens — correctness, edge cases, tests — is a part of
   one question (ADR-0009), in a context of its own, answering `finding`s
   only: a new intention, `{severity, title, why, cause, symptom, fix}`,
   whose quotes the engine finds again. The commit messages are given as
   claims to check against the code, not as proof (amended: the claims
   lens contests them, #126). A lens may be asked to
   look for a number of candidates first, from the change's size (a floor
   on candidates only, never on what is shown; its worth measured by #90);
   finding nothing is not a failure, and nothing requires a finding to be
   shown.
   *(Amended 2026-10-06: on a machine the lenses share one call, the
   change given once; see Amendment, #147.)*
3. **The engine checks the quotes.** A finding whose cause, or symptom, it
   does not find again — in the file at the head of the range, or among the
   lines the change removed — is dropped and said (`finding-unfounded`),
   never silently.
4. **Related or not, decided by the cause.** Each finding quotes its
   *cause*. If the quote lies on a line the change added or removed, the
   finding is the change's — even when its symptom is elsewhere, a caller
   the change broke — and its author fixes it: the developer or the person
   for code, the product owner for a spec. Otherwise it is not theirs to fix
   there: deeper, structural, there before. It becomes an issue, through
   the one way in (ADR-0018): a key per subject hidden in its body, an open
   issue holding it left as it is, `needs-triage`, the product owner's state
   naming its file and the commit, a cap a run. It is not posted on the
   merge request.
   *(Amended 2026-10-06: a kept line beside a removal is the change's too;
   see Amendment, #224. Amended 2026-10-14: so is one further down using
   a name a removed line of its function tested or assigned; see
   Amendment, #357.)*
5. **A judge for each important finding**, apart, at the best independence
   available, the level said in the verdict (ADR-0005): at least `model`
   for a merge request the developer role opened, `context` for a person's
   (`judge-at-least`). A no drops the finding, said with the judge's reason
   (`finding-judged-no`); a finding not verified is shown as such. A nit is
   not judged, and one outside the change is left, counted. The judge asks
   the lens's question (#223): whether the quoted code fails, or, for the
   tests lens, whether a test exercises the behaviour, read from the tests
   that touch the cause's file.
6. **The verdict by rules.** The rules' findings block; what the lenses
   find warns until #90 has measured it, then a verified important finding
   blocks (`ai-findings: block`). The reviewer never approves, never
   patches, never merges: a lens proposing a patch is refused, and the lens
   counted as not answered. The person merges.
   *(Amended 2026-10-06: `ai-findings` is set by lens too, each lens
   blocking once it earned it; see Amendment.)*

**Outputs.** The findings as SARIF and GitLab's Code Quality report (as
every role's), and one summary comment on the merge request, edited on each
run. Inline review comments, native to each forge, wait for the bot's own
identity (#81).
*(Amended 2026-10-12: each finding is a comment on its line, in the
forge's own review; see Amendment, #277.)*

**Caps.** Findings a review usually holds (`findings-weigh-at`: past
it, the reader weighs which matter most and says what it left; none is
cut); issues opened a run (`issues-max`); tokens (`ai-max-tokens`); only commits not
reviewed yet: the record, hidden in the summary comment on a merge request
and in the git directory on a machine, holds the commits a review answered
whole (ADR-0013's way). A lens that failed leaves them unrecorded, and the
run says it did not review them whole. An agent unreachable ends the run
`blocked-external`, the rules' findings still said.
*(Amended 2026-12-16: the owner decided a count opens a judgement, never a
cut: `findings-max`, `questions-max` and `finder-floor` became
`findings-weigh-at`, `questions-weigh-at` and `finder-hint`.)*

**Depth.** On a merge request, one lens a push, in turn; every lens on the
machine, and once on the merge request when it becomes ready
(`--input lenses=all`).

**What it does not do.** It runs no Verification command — the tests and
the gates do; its tests lens checks that a test covers each behaviour the
change adds or changes.

**Spec review** (built, #128, see the Amendments). Its input is a file or an issue's number; on the
forge it runs after the product owner refines an issue, which goes `ready`
only once no important finding is open: a loop between the product owner
and the reviewer, five rounds at most, then a question to a person.

**The developer's loop** (with the developer role, #117): the reviewer hands
over to the developer, five rounds at most, then `human`.

**Opt-in.** `workline init --review` adds the reviewer to a project's
merge-request line; on in workline's own repository.

## Consequences

- An agent's change is read before a person reads it, and the person reads
  findings that were quoted, found again and judged, not guesses.
- What was there before goes to the backlog, once, not to the author of an
  unrelated change.
- A finding costs a call to a judge; a push, one lens; a review on the
  machine, every lens: tokens the record and the caps bound.
- Until #90 measures them, the lenses' findings only warn: a merge request
  is not held by a model's opinion.
- The engine learned two things any role may use: parts answering what the
  role names (`part-intentions`), and questions for a judge written by
  `pre`, each answered apart (docs/spec/role-contract.md).

## Amendment (2026-10-06)

- **`ai-findings` by lens** (#222): one value, `warn` or `block`, still
  sets every lens; a map sets each lens apart,
  `{correctness: block, edge-cases: warn}`, a lens not named warning.
  #90's step 1 found the lenses unequal ([roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)):
  correctness ready to block, edge cases in doubt, tests not ready. One
  switch for all would hold a merge request on the weakest lens's guess,
  or let the strongest lens's defect through.
- **A value or a lens the reviewer does not know stops the run**, never
  read as `warn` (principle 12).
- **Two findings on one line**: of two important ones, the one from a lens
  that blocks leads, so a merge never turns a blocking finding into a
  warning.
- **Workline's own line stays at `warn`** until a measure over five runs a
  case ([ADR-0014](0014-checked-is-earned-by-what-was-read.md)); the
  maintainer switches correctness to `block`.

## Amendment (2026-10-06, #229)

- **Findings on one line are grouped, each judged by its lens.** Merged
  and judged once by the leading lens's question, a tests-lens "no test"
  under a correctness finding was refused with it
  ([roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md), restock).
- Grouping only shapes what the author reads: one row, the others beside
  the leader, each with its own verdict. A refused finding is dropped
  alone (`finding-judged-no`).
- **The leader**, once judged: a verified finding first, then one from a
  blocking lens, then an important one; the group blocks when a verified
  important finding of a blocking lens is in it.
- **Cost**: one judge call for each important finding, shared line or not.

## Amendment (2026-10-06, #226)

- **A blocked merge request still gets the comment.** A block applied
  nothing, as for every role: no comment, the record not moved, the
  next push reviewing the same commits again, and the author reading the
  finding only in the job's verdict. A block is when the author most
  needs it.
- **The engine**: a role names in `on-block` the intentions a blocked run
  still applies, those that only say why (docs/spec/role-contract.md,
  step 5); the run still blocks. The reviewer names `comment` and
  `issue`: its summary comment, the record in it, and the issues outside
  the change the comment counts.
- **The comment**: what blocks first, marked `**blocks**`, then the
  warnings. The record moves when every lens answered, as on a pass; a
  rule that blocks writes the comment too, the record left as it was.
- **The templates**: the trust split is kept. The proposing job, with the
  AI key, fails by the verdict; the applying job, with the write token
  and no AI key, runs whatever the judge's outcome (`if: always()`,
  `when: always`) and writes what is pending. GitLab's gardening apply
  had no `when: always` (#142); GitLab's proposing jobs now warn on an
  agent out of reach (3), as GitHub's do.
- **Rejected**: posting the comment from the proposing job (a write token
  beside the AI key, against
  [principle 6](../PRINCIPLES.md)); a third job only for the comment
  (one more job for what `workline apply` already does).

## Amendment (2026-10-06, #224)

- **A removal's exposed lines are the change's.** #90's step 1: every
  lens found the guard removed from `Page`, each quoting
  `from := (p - 1) * size`, a line the change kept; the engine sent the
  change's defect to an issue ([roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)).
- **The rule**, in order: a cause on a line the change added; else on a
  kept line within three lines of a removal; else on a line the change
  removed, even one whose text is also kept elsewhere; else outside the
  change.
- **A removal** is a hunk taking away more lines than it adds; three is a
  unified diff's default context. A hunk replacing lines one for one
  exposes nothing: its added lines are the change.
- **The cost**: a defect from before the change, quoted within three
  lines of a removal, goes to the author, not to an issue. Kept small by
  the window; the judge still verifies it.
- **Rejected**: asking the lens which lines a finding is about (the model
  says, the engine does not check: the split this ADR made mechanical);
  the whole function around a removal (a long function sends every
  defect in it to the author).

## Amendment (2026-10-06, #147)

- **A full review's cost, measured** ([roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)):
  #146's eight commits, every lens, 430k tokens in. Its prompts replayed
  with no agent: the lenses 64%, each sent the same change and files; two
  tests judges 29%, 68k characters of tests each.
- **The lenses together** (`lenses-together`): one call for the lenses of
  a run, the change given once, each finding naming its lens and still
  judged by its lens's question. "Lenses run apart" gives way on a
  machine; the setting turns it back, and a merge request asks one lens a
  push anyway.
- **Each file once**: whole, the change marked in it, while the files fit
  `code-lines-max` (600); the others by the change's hunks.
- **The judge's material**: the change within 40 lines of the cause; a
  tests judge 300 lines of tests (`tests-lines-max`), the rest named.
- **A budget**: `ai-max-tokens`, 200000 a run. Once spent, nothing more is
  asked, said; a lens not asked or a finding not judged leaves the commits
  unrecorded. The summary says the tokens used against it, each call's in
  `out/review.json`.
- **The result**: 453k tokens in, estimated, down to 142k for the same
  review.
- **Rejected**: one judge call for several findings (a judge answers one
  question, [ADR-0005](0005-independence-takes-the-best-level-available.md));
  estimating a call before making it (the cap is checked against what was
  spent, docs/spec/role-contract.md); characters / 4 as the estimate (1.2
  characters a token on this code).

## Amendment (2026-10-06, #126)

- **Intent.** A change saying it closes an issue (`Closes #4`, `fixes`,
  `resolves`, `implements`; in a commit or the merge request) has the
  issue read from the forge: its Need, Verification and Scope, up to
  `issue-lines-max` (80) lines, given to the lenses. The `intent` lens
  says what the issue asks and the change does not do or prove, its
  cause quoted from the issue (`path: "#4"`), found again there and the
  change's; and what the change does past the Scope, its cause the code.
  Its judge is shown the issue, and for a cause in the issue the whole
  merge request's change (base..head, commits reviewed before included)
  up to `code-lines-max`: on a merge request reviewed push by push, the
  lens reads the new commits only, and a part an earlier one did is
  refused by the judge, not reported missing.
- **No issue, no intent lens**: a lens with `needs: issue` is not asked
  of a change closing none, said in the summary; one it cannot read is
  said (`issue-unread`), never a silent pass (principle 12).
- **The author's claims contested.** The commit messages are given whole
  (trailers left), with the merge request's title and body, as testimony,
  up to `testimony-lines-max` (80) lines. The `claims` lens
  (`cites: claim`) quotes each claim the change contradicts, found again
  in what the author said or dropped, its cause the contradicting line;
  its judge asks whether that line contradicts that claim.
- **A hint on finders only**: `finder-hint` tells a lens about how many
  candidates to expect, never a quota; a lens answering nothing leaves
  the review clean, nothing judged, the commits recorded. Its worth: #90.
- **Same call**: both are lenses, asked in the lenses' one call
  (`lenses-together`), each with its own judge question in its front
  matter (#223); on a merge request, in turn with the others.
- **Cost**, offline on #146's review: the lenses' prompt 0.7% larger,
  3.0% with an issue closed (about 2k tokens); a judge call for each
  important intent or claims finding.
- **Rejected**: the issue in every lens's call (paid on each push of a
  merge request whatever the lens); a claim checked by the model's word
  (the engine finds the quote again, as for a cause); an intent finding
  with no quote (the issue's words are the cause).

## Amendment (2026-10-06, #126: a decision for a person)

- **A third outcome.** A finding was the change's (the author fixes) or
  an issue. A trade-off, a design choice, a behaviour the issue leaves
  open is neither: forced into a fix, it asks the author to guess; into
  an issue, nobody decides it.
- **Marked by the lens**: `decision`, the question for a person, in its
  finding; one line in the lenses' instruction, one in the intent lens.
- **Guarded by the engine**, so it is no way past the judge:
  - its cause found again like any other, in the change or the issue it
    closes; elsewhere it is dropped, said (`finding-unfounded`), never
    an issue;
  - never important, never judged, never blocking, never counted as a
    finding on the change; one a line (in an issue, one a quote),
    past `questions-weigh-at` (3) a run, the lens weighs which a person
    must decide and says what it left, none cut;
  - the lens is told what fails is a finding, never a decision; a defect
    marked as one still reaches a person, as a question, not lost.
- **Shown**: the summary comment asks each under **Questions for a
  person**, one line, its cause quoted, apart from the findings' table;
  the verdict's summary counts them; locally, a `decision` finding of
  level `question` (SARIF `note`, Code Quality `info`), and `questions`
  in `out/review.json`.
- **Answered** by a reply on the merge request: the reviewer does not
  wait, nor read it back; the record moves as on any run.
- **Not the product owner's tick**
  ([ADR-0025](0025-a-persons-tick-is-done-ignored-runs-pause.md)): a tick
  is a yes to a proposal the engine then applies; a question leaves the
  engine nothing to apply: the person decides, the author follows.
- **Cost**: no judge call; the lenses' prompt 0.4% larger on #146's
  review, offline ([roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)).
- **Rejected**: a decision judged (a judge says whether code fails, not
  what a person wants); one opened as an issue (nobody decides it before
  the merge); a `severity: decision` (the question itself is the mark).

## Amendment (2026-10-06, #126: the diff alone)

- **A facet given the change only.** A reader holding the files and the
  author's words explains a line away; one holding the change alone reads
  what it says by itself. The `diff-alone` facet (lenses/diff-alone.md)
  is asked apart, its task the change (`git diff -U3`, up to
  `diff-lines-max`) and its own text: no file whole, no commit message,
  no merge request, no issue.
- **A call of its own**: the lenses share one call (#147); this one
  cannot share their material without losing what it is for. On a merge
  request, each push when on, beside the lens in turn.
- **The same way after**: its findings' quotes found again in the files,
  routed by where the cause lies, the important ones judged with the
  usual question and material (the code around the cause, the change
  near it); `ai-findings` may name it.
- **Off by default, by measure** ([roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)): on the
  evaluation's twelve cases, alone, 10 of 11 planted defects shown on the
  change (the eleventh, an answer that did not read), nothing false
  shown, 82k tokens in and out; but every defect it found, the lenses
  found too (#90's step 1, since #224). On #146's review its prompt is
  64k characters, about 53k tokens, a third more on a 142k review.
  `diff-alone: true` turns it on; `--lenses diff-alone` asks it alone.
- **Rejected**: the facet as one more lens in the shared call (it would
  read the files); its own judge question (a judge reads the code, the
  facet's narrow view is no reason to judge it otherwise).

## Amendment (2026-10-07, #128: a spec on a machine)

- **The spec column, on a machine.** `workline review --spec <file>` or
  `--issue <n>` runs the reviewer's `spec` event (`--input spec=` or
  `issue=`): the file as it reads in the working tree, or the issue's
  body from the forge, up to `spec-lines-max`.
- **Lenses of its own** (`spec-lenses`, `subject: spec` in their front
  matter, refused under `lenses` and the reverse): ambiguous,
  unverifiable, out of scope, contradicted by the code; borrowed from the
  requirements smells and ISO/IEC/IEEE 29148's unambiguous and
  verifiable (docs/research/code-review.md). Together in one call (#147).
- **The same pipeline**: each cause found again in the spec (`file:line`,
  `#12:line` of the body), a symptom in the code at HEAD; the important
  ones judged by their lens's question (#223); a `decision` for an open
  point (#126); the verdict by `ai-findings`. Every finding is the spec's
  author's: none goes to an issue.
- **The code it names** (`needs: code`): the code files and the functions
  the spec names, up to `code-lines-max`; none, the contradicted lens not
  asked. Its judge (`reads: code`) is shown the function the symptom lies
  in and those it reaches (#127).
- **No record**: a spec is read whole each run.
- **Seam for the forge** (part 2): the `spec` event takes an issue's
  number, so a line can route it after the product owner's refine; the
  hold on `ready`, the answers and the five rounds are not built.
- **Cost** ([roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)): the lenses' prompt 9k
  characters on #128's own body, 13k on a spec naming one Go file; at
  most the spec and 600 lines of code. Tried on workline-sandbox#43: both
  planted defects found and verified, 22.5k tokens.
- **Rejected**: the code lenses on a spec (they read a diff); the spec in
  the code review's call (paid on every push); the PO's refine reading
  the findings now (part 2).

## Amendment (2026-10-07, #128: a spec on the forge)

- **Where it runs.** The reviewer on `schedule`, after the product owner
  in the gardening line (`schedule: [documentalist, product-owner,
  reviewer]`), opt-in as on merge requests. One issue a run: the first
  in the backlog's order the product owner keeps, not ready, its four
  sections written, its body not read as it is.
- **Where the findings live**: one comment on the issue
  (`sticky=reviewer/spec`), edited each review, hiding a record the
  engine reads back: the body's digest, the round, the important
  findings open and the sections they lie in. Open: an important
  finding not refused by its judge; a nit or a decision holds nothing.
  A record that does not read is never none (#302): the issue is passed
  over and held, said each run, until a person deletes the comment or
  accepts the issue — read as none, it cost an agent call a night.
- **The hold**: the product owner's `ready` check, when the line runs the
  reviewer after it. Dropped while the reviewer has not read the body as
  it is (`spec-not-reviewed`), while its record does not read
  (`spec-record-unread`), while a finding is open
  (`spec-findings-open`), once the rounds are spent
  (`spec-rounds-spent`). The same at every autonomy level
  ([ADR-0026](0026-the-product-owners-autonomy-is-a-level.md)): a check,
  not a mode. Released by the engine, with no agent, once the reviewer
  read the body as it is and found nothing open.
- **The answer**: at its next refine, the product owner is given the
  findings and rewrites the sections they lie in that are still its own
  (a draft, or a text as it wrote it, recorded in its state's `wrote`); a
  person's section is never rewritten: it `ask`s the reporter
  ([ADR-0021](0021-the-product-owner-talks-with-the-reporter.md)). No
  second mechanism: the reviewer reads the new body, and a finding no
  longer found is answered.
- **Five rounds** (`spec-rounds`): reviews in a row that leave a finding
  open; the sixth asks no agent, puts a question to a person on the
  issue, and stops reading it. A person answers with `workline:accepted`
  (their yes to the issue as it reads, which lifts the hold at any round),
  `workline:ready` by hand, or by deleting the comment.
- **Cost**: one spec review a run, one lens call and a judge for each
  important finding, within the reviewer's `ai-max-tokens`; the product
  owner's prompt grows by the comment, clipped at 3000 characters. On the
  sandbox, 19.2k to 23.3k tokens a review, three or four judges
  ([roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)).
- **Rejected**: the hold as a label of the reviewer's (a second state to
  keep in step); the reviewer in the product owner's call (one role, one
  job); rewriting a person's section to answer a finding (principle 1).


## Amendment (2026-10-12, #129: every lens once when ready)

- **What was missing**: the engine took `--input lenses=all`, no template
  passed it; and the record holds the commits a review answered whole,
  whatever lens: a run with every lens after some pushes was given only
  the commits not reviewed yet, perhaps none.
- **The run on ready reads the whole change**: on a merge request,
  `lenses=all` starts at the base, commits reviewed before included; it
  records them and counts one run, the turn going on from there.
- **Told by the forge's own signal**, in the templates:
  - GitHub: `opened` with the pull request not a draft, and
    `ready_for_review`, which the template now listens for.
  - GitLab: marking a draft ready starts no pipeline (GitLab's
    gitlab-org/gitlab#25426, paused). The next one does: the merge
    request no draft (`CI_MERGE_REQUEST_DRAFT`, GitLab 17.10, else the
    API's `draft`), and its system note "marked this merge request as
    **ready**" newer than the reviewer's summary comment, or no comment
    yet. Notes and the merge request are read with the job's own token
    (`CI_JOB_TOKEN`); unread, one lens, said in the log.
- **Cost**: the run on ready is a full review, every lens on the whole
  change, as on a machine; within the same `ai-max-tokens`, unchanged.
- **Owed when a rule holds it**: the run on ready a rule blocks asks no
  lens; its record says so (`owed=all`), and the next run on the merge
  request, whatever the template passed, reads every lens on the whole
  change, then owes nothing. Only then: once the lenses were asked, a
  budget spent or a lens failing owes nothing, or each push of a change
  too large for the budget would pay a full review.
- **Rejected**: the record saying which lenses read each commit (a
  record per lens, kept in step on every push, to spare a review once a
  merge request); every lens on every push of a ready merge request (the
  cost #147 cut); a label marking the review on ready (a second state
  beside the record).

## Amendment (2026-10-12, #277: each finding on its line)

- **Each finding with a line is a comment on it**, in the forge's own
  review: GitHub's pull request review, event `COMMENT`; GitLab's
  discussions on the diff. The author answers it, or resolves it, there,
  as a person's. The summary comment keeps a row for each, its title,
  and links to the review.
- **Not waiting for #81**: a comment only says what was found, as the
  summary did, and a review of event `COMMENT` neither approves nor
  blocks, whoever posts it. Telling an agent from a person on the forge
  stays #81's.
- **One comment a finding**, keyed by its lens or rule, its file and the
  line's text: open on the merge request, not posted again; resolved and
  found again, posted again. Two lenses on one line, two comments, each
  resolved apart.
- **The diff read first**: GitHub refuses a whole review for one line its
  diff does not show (422); GitLab takes it as a discussion on no line,
  silently (both tried live, [roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)). Such a
  finding, or one a forge refuses (a token without the right), goes in
  full into the summary comment, said, never a failed run.
- **The trust split kept**: the proposing job proposes the comments with
  the summary, the applying job posts them with the write token
  ([principle 6](../PRINCIPLES.md)).
- **Rejected**: one comment a line, the lenses grouped (resolving one
  finding would resolve the other); a key holding the line's number
  (lines added above would post it again); a review of its own for each
  GitHub comment, to get past a refused line (a notification each); an
  unshown line's finding forced onto the nearest line shown (the comment
  would point at code it is not about).

## Amendment (2026-10-12, #326: a block stands until a commit answers it)

- **What was wrong**: a review that blocked still recorded its commits as
  read. Run again with nothing new — the job again on the same commits, a
  merge of the base that settled nothing — only the rules ran, and the
  check turned green over a finding nobody answered
  ([roles/reviewer/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)).
- **The record keeps what blocked**: each finding that blocked, its lens,
  its cause quoted, the commit reviewed; a line of its own beside the
  record (`workline:blocks`), JSON with no `--` in it, which an engine
  before it leaves. One that does not read is said, the record read as
  unread (`record-unread`).
- **It stands** on every run that reads nothing new, a rule holding it or
  no agent included: no agent asked, the summary naming it, marked
  `**blocks**`.
- **It goes when a commit answers it**: its cause no longer found on the
  change, as the engine finds a lens's (principle 4); or its lens reading
  the cause's file again, in a whole review, without finding it, or its
  judge saying no. Found again and verified, it is the new review's,
  shown once. Its lens set back to `warn`, it goes.
- **A commit elsewhere does not answer it**: the lens in turn reads the
  new commits only, and would never see the cause again.
- **No person's lift**: resolving its comment on the line is a reply, not
  a verdict. The person merges where the forge lets them, or sets the
  lens to `warn` (principle 1).
- **Rejected**: the findings read back from the summary comment's table
  (text written for people, cut to a title on a line, #277); a block
  dropped on any new commit (an unrelated one would turn it green); a
  block kept until its cause's line changes, whatever its lens reads
  again (a finding the lens no longer makes would hold the merge request
  for good).

## Amendment (2026-10-12): the person accepts, the forge merges

[ADR-0042](0042-the-engine-merges-by-the-projects-policy.md), built by
[#321](https://github.com/JN0V/workline/issues/321) at its `cautious` level.

- **"The person merges" becomes "the person accepts, the forge merges"**
  where the project sets `merge:`: a person's `workline:accepted` on the
  pull request, then the forge's own auto-merge, which `workline follow`
  turns on.
- **The reviewer's verdict counts there**: a review with no agent, a lens
  not answered or the tokens spent (not reviewed whole) leaves auto-merge
  off, said in the job's summary. A block stands as before.
- **The reviewer still never approves, never patches, never merges.**

## Amendment (2026-10-14, #357): a removal's reach

- **The window was too short.** A guard removed opens a defect where
  the guarded name is used next, often more than three lines below. The
  evaluation's `Page` lost its guard on `p`, and the lenses quoted a use
  of `p` further down: the engine sent the change's defect to an issue.
- **The rule, after the removed lines**: a kept line is the change's
  when, below a removal in the same function, it uses a name a removed
  line tested (after `if`, `while`, `for`, `case`…) or assigned. Its
  comment goes on the line where the removal shows, which the merge
  request's diff holds.
- **Mechanical**: the function is found as the judge's reach finds it,
  Go by its parser, other languages by their definitions; names are words
  that are not keywords, fields after a dot, nor calls. No agent decides.
- **Narrower than the whole function**, which #224 rejected: a defect
  from before the change on other names in that function stays outside
  it. The cost: one from before on a guarded name goes to the author;
  the judge still verifies it.
- **Rejected**: following what the names flow into (a name assigned from
  a guarded one), which needs a parser of each language and reaches
  most of a function.

## Amendment (2026-10-14, #359: the run on ready told by the state too)

- **What broke**: a push now cancels the judging run still going
  ([#359](https://github.com/JN0V/workline/issues/359)). GitHub told the
  run on ready by the event alone: cancelled, it wrote nothing, and the
  next push got one lens.
- **Told by the state and the record too**: the templates pass the merge
  request's draft state on every run (`--input draft=true|false`). On a
  merge request no draft whose record does not say every lens read it,
  the run reads every lens once, on the whole change, as with
  `lenses=all`. The record then says so (`read=all`), and the next push
  gets one lens. `lenses=all` on the event stays: the first run, and a
  merge request marked ready again with no push between.
- **Written once every lens answered**, so a merge request never ends
  unreviewed whole in silence. A run on ready where one did not (its
  answer unreadable after its one retry, its budget spent) writes
  `retried=once`: the next push asks every lens again, once, said in the
  comment (`every-lens-again`). Failing again, `read=all` is written all
  the same, and the comment says the change was not reviewed whole by
  every lens (`every-lens-not-whole`): no full review on every push of a
  change too large for the budget. This replaces "a lens failing owes
  nothing" above.
  *(Amended 2026-10-20: `read=all` is no longer written for a run that
  did not read; the lenses that did not answer owe the change; see
  Amendment, #588.)*
- **An agent out of reach** writes no comment, so no mark: the next push
  asks every lens again, nothing spent in between.
- **A draft forgets it**: a run on a draft drops `read=all`, so a merge
  request turned back into a draft, then ready, is read by every lens
  once more, as on GitHub's second `ready_for_review`.
- **Only a record that reads counts**: a record that does not read says
  nothing of it, so that run reviews every commit with one lens. Every
  lens on each push of a merge request whose notes the job cannot read
  would be the cost [#147](https://github.com/JN0V/workline/issues/147)
  cut.
- **Both forges, one rule**: GitLab's template already reads the state
  (its ready note against the reviewer's comment). It passes `draft` too,
  so a pipeline on ready a push cancelled is caught the same way.
- **Cost, once**: a merge request no draft whose record predates
  `read=all` gets every lens on its next push.
- **Rejected**: sparing the run on ready from the cancel (GitHub's
  concurrency cannot); the forge's timeline, a ready event newer than the
  reviewer's comment (a second reading, the record already read).

## Amendment (2026-10-17, #433: several specs a night)

- **What changed**: with the spec review on for workline
  ([#424](https://github.com/JN0V/workline/pull/424)), the product
  owner's ready waits on it. One spec a run left 10 refined issues
  waiting up to ten nights
  ([#433](https://github.com/JN0V/workline/issues/433)).
- **Up to `specs-per-run` a run** (5, 1 to 20 expected; out of it said,
  read as set, below 1 as 1): the issues that wait, in the backlog's
  order. Each is read as one alone: its lens call, its judges, its
  comment and record. This replaces "One issue a run" and "one spec
  review a run" above.
  Amended 2026-12-16: the owner's decision that a count is an indicator
  a judgement answers, never a refusal on its own.
- **The rest wait**, said (`spec-waits`): the next run takes the queue
  again in the backlog's order, so they come first unless one is put
  before them.
- **The tokens spent**: the specs after are not read. Nothing is written
  on them, their record stays as it was, each is said (`spec-not-read`)
  and read at the next run. A spec read part way is not whole, as before.
- **A question to a person** (the rounds spent) takes no place, and is
  written in the same run, with no agent too.
- **Why five**: the dearest spec measured costs about 41k tokens; five
  spend about 205k, within the 300k a run allows
  ([measured](../research/code-review.md#the-reviewers-cost-measured)).
- **Rejected**: the engine going round, a spec a round. In CI the judging
  job applies nothing between rounds, so each round would read the same
  issue. Also rejected: `findings-max` shared by the specs; each has its
  own comment.

## Amendment (2026-10-17, #446: a change too large read in parts)

- **What was wrong**: the caps are in lines (`diff-lines-max` 1500,
  `code-lines-max` 600), the call's budget in tokens
  ([#446](https://github.com/JN0V/workline/issues/446)). A change of
  +858 −415 lines in 78 files gave one call of 130,196 characters, about
  107.5k tokens; on the forge, one lens alone, 110.4k. Refused, it was
  never reviewed: each push refused again, the verdict red. Past 1500
  lines, a change was cut in silence, recorded as reviewed whole.
- **What filled it**, offline, a recording agent: the hunks of the files
  too long to give whole 74.5% (conformance cases 47k characters for 420
  lines, Go 38k, fixtures 10k); the files given whole 20.6%; the
  instruction, lenses, testimony, contract and policy 5%. Its 41 docs
  were left by `ignore`: nothing ignored was there to leave out.
- **In parts, as a doc too large is judged**
  ([ADR-0009](0009-docs-far-behind-are-judged-in-parts.md)): only a
  change past one call — the role's context budget, measured as the
  engine measures a prompt, or `diff-lines-max`, now the lines of hunks
  one call reads. Each part: the lenses, what the author says, the issue
  closed, every file by name, then a share of the files in path order,
  packed to fill the budget. A file larger than what is left is cut by
  hunks or by lines, every line read once.
- **Merged by the engine, no AI**: each part's findings found again in
  the whole change, grouped by line and judged as one review's. A part
  unanswered: the lenses failed on its files, the commits not recorded.
- **`parts-max`** (2, from 1 to 8): past it, no lens is asked, no token
  spent, and `review-not-whole` says how many parts it would take. Two
  parts spend at most two budgets, 200k, leaving the judges a third of
  `ai-max-tokens` (300k).
- **The result**, the same change offline: two calls, about 94.0k and
  23.7k tokens; one lens, 92.9k and 22.6k.
- **The blind spot**, ADR-0009's: a defect seen only across two files in
  different parts. Each part knows every file by name and is told not to
  report missing what another part may hold; the judge reads the code it
  needs ([ADR-0045](0045-the-judge-asks-for-the-code-it-needs.md)).
- **Rejected**: leaving the conformance cases out (tests the tests lens
  reads: a choice of what is reviewed, not of its size); cutting the
  change at the budget (never reviewed whole, recorded as if it were); a
  larger budget (the role's context, principle 3); `parts-max` drawn from
  `ai-max-tokens` (estimating calls before making them, rejected in
  #147's amendment). The diff-alone facet, off, stays one call.

## Amendment (2026-10-19, ADR-0050: the lenses that warn, off the verdict's path)

- **What was wrong**: on a merge request the head's verdict waited for
  every lens a push took, and their judges, though a lens set to warn
  (`ai-findings`, the default) can never block it
  ([ADR-0050](0050-each-act-has-its-moment-and-a-wait-budget.md#2-an-act-over-its-budget),
  step 3).
- **Two runs, the same lenses**: a push still takes one lens in turn,
  every lens once when ready. The verdict's run (`route --warn-apart`)
  asks those that block and their judges; a run apart
  (`route --warn-only`, role.yaml's `apart`) asks those that warn, beside
  it, and posts once they answered. The rules block on the verdict's run
  only; while they block, neither asks a lens.
- **Each run its own comment and record**: the summary comment the
  verdict's, a comment of their own the lenses that warn's. One comment
  written by two applying jobs at once could lose a write; neither run
  waits for the other nor loses what the other did not read. The first
  run apart on a merge request reviewed before takes up its record.
- **Never on the verdict**: the run apart writes none; its job fails on
  the engine's own error only; a lens failing there is said in its
  comment. A warn finding may post after the verdict, and after a merge
  the policy made on it
  ([ADR-0042](0042-the-engine-merges-by-the-projects-policy.md)).
- **Unchanged**: a machine's `workline review`, every lens in one run; a
  line not told either flag, as before.
- **Rejected**: one comment with a region a run (a lost write, no
  concurrency group holding both applying jobs without cancelling a
  judge); each run its own turn (the lens that blocks every push: one
  call more a push); the run apart after the verdict, in the default
  branch's workflow (the agent's token beside the pull request's code,
  with the base's cache in reach).

## Amendment (2026-10-19, ADR-0050: no lens on a draft)

- **What changed**: a draft got one lens a push, its judges too
  ([ADR-0050](0050-each-act-has-its-moment-and-a-wait-budget.md#4-what-the-table-holds-to),
  step 5). Told `draft=true`, the engine now gives every role of the
  line no agent: the rules still run and block; no lens, no judge.
- **Said plainly**: `ai-waits-for-ready`, a warning, says every lens
  reads the whole change once it is marked ready. With no agent set, the
  review still says it waits for a person (`not-reviewed`).
- **Ready, once, as before**: `lenses=all`, or a merge request no draft
  whose record does not say every lens read it.
- **A draft again**: its run asks no lens and posts nothing new; the
  last review stands. Only its record forgets `read=all`, the comment
  otherwise kept, so ready again reads every lens once more, as the
  #359 amendment has it.
- **Nothing gets through**: a draft never merges
  ([ADR-0042](0042-the-engine-merges-by-the-projects-policy.md)), and
  the merge policy reads a draft's verdict as a review to come
  (`waits`, GitHub's status pending), never a pass, until the run on
  ready gives its own.
- **Rejected**: one lens a draft push (its cost on every push); no
  line on a draft (the rules and gates are the first result); a failed
  status on a draft (a red check people learn to skip).

## Amendment (2026-10-19, ADR-0050: after ready, only what is new)

- **What was spent again**: after the run on ready, a push's lens read
  only the commits not reviewed, but a finding read again — the run on
  ready again, a review not whole read at the next push — had its judge
  asked again, the same answer bought twice; and a push of many commits
  was read whole by a lens that only warns
  ([ADR-0050](0050-each-act-has-its-moment-and-a-wait-budget.md#4-what-the-table-holds-to),
  step 6).
- **A finding judged once** ([ADR-0013](0013-what-was-judged-is-not-asked-again.md)'s
  rule, for the judges): its line in the comment keeps what it was judged
  on — the patch id of the merge request's change to the cause's file,
  and a key of the finding, its lens, quotes and symptom, the tests or
  issues its judge reads. The same again: no judge asked, the verdict
  kept and said; a yes keeps its independence, a no its reason. A
  commit changing the cause's file again makes a new patch: judged
  again. This replaces, for those, "a judge for each important finding".
- **Five new commits a push for the lenses that warn**
  (`commits-per-push`), after ready: those changing code counted, the
  oldest first. The lens reads up to the fifth; those are recorded, the
  rest left, said (`commits-left`), read first at the next push or when
  the run runs again. The quotes are still found at the head.
- **Never capped**: a lens that blocks, the run on ready, a machine's
  review. What can hold the verdict is never left unread; a block stands
  while the head still has its cause, as before.
- **Rejected**:
  - The newest five read, the older left: those would never be read,
    the record holding every commit below the newest.
  - A key on the whole change's patch id: any new commit would judge
    every finding again, the case this saves.
  - A key on everything the judge is shown: it names functions from the
    finding's own words, which differ at each call; the same finding
    would never match.
  - A cap on a lens that blocks: a commit left unread could let a
    blocking finding through (principle 12).

## Amendment (2026-10-20, #570: a block looked for where it was found)

- **What was wrong**: on [#568](https://github.com/JN0V/workline/pull/568),
  correctness blocked on a line the change added, quoting a part it
  shared with the line of `main` it replaced. A commit rewrote the added
  line; the block still stood, its quote found on `main`'s line, which
  the change removes. Only a whole review, draft then ready, lifted it
  ([#570](https://github.com/JN0V/workline/issues/570)).
- **The side is recorded**: each block keeps where its cause was found,
  the head's lines (added, kept beside a removal, a removal's reach) or a
  line the change removed (`side` in `workline:blocks`).
- **Looked for on that side alone**: a block found at the head stands
  while the head still holds its quote there; one found on a removed
  line, while the change still removes it. A lens's new finding is
  still found on either side, in the order of the #224 amendment.
- **A block recorded before** has no side: looked for on both, as
  before. It may still stand past its fix, until a whole review; never
  dropped unread (principle 12).
- **Rejected**:
  - Never a removed line for a block: a removal's own defect, a guard
    taken away, would go at the next push with the removal still there.
  - Guessing an older block's side from the commit it was found at: that
    commit may be gone after a force-push, and a wrong guess drops a
    block in silence.

## Amendment (2026-10-20, #588: a lens that did not answer owes its commits)

- **What was wrong**: on [#582](https://github.com/JN0V/workline/pull/582),
  the lenses that warn failed to answer on the run on ready, then on its
  retry. The #359 amendment wrote `read=all` all the same. The run run
  again fell on correctness's turn, which blocks: the run apart asked
  nobody, recorded the 4 commits and their patch ids, and said "No
  finding on the commits reviewed"
  ([#588](https://github.com/JN0V/workline/issues/588)).
- **A lens that did not answer owes its commits**: the record names it
  (`failed=`) and holds none of them. The next run of its side, a push
  or the same run again, asks it first, whosever turn it is. No run
  records those commits before it reads them, so no patch id of theirs
  either: a patch is judged once only when it was truly read.
- **`read=all` is written only when every lens answered**: past the run
  on ready's retry, the lenses that did not answer are asked alone, on
  the whole change, until they do; the others are not asked again.
- **Cost**: the lenses that did not answer, together in one call by
  default, each push until they answer; as a lens failing on an
  ordinary push is asked again. A change too large for one call is read
  in parts, or not asked at all past `parts-max`
  ([#446 amendment](#amendment-2026-10-17-446-a-change-too-large-read-in-parts)).
- **A draft forgets it**, as `read=all`: ready again reads every lens.
- **Rejected**: one lens a push after the retry, as before (the turn
  passes to the other run's lens, which records what no lens of this
  side read); asking every lens again at each push (those that answered
  read the change already).

## Amendment (2026-10-21, #591: commits left past five a push are read)

- **What was wrong**: the run apart, on claims's turn, read five of seven
  new commits and left two, said. Run again, the turn was correctness,
  which blocks: the run apart asked nobody, recorded the two, and said
  "No finding on the commits reviewed". No lens that warns read them
  ([#591](https://github.com/JN0V/workline/issues/591)).
- **The record names the lenses that left them** (`left-by=`). When the
  next run apart has no lens of its own in turn, it asks those lenses,
  on the commits the record does not hold, instead of recording them.
- **Otherwise unchanged**: on a turn of a lens that warns, the lens in
  turn reads them, as before; a run that records commits names nobody
  again, unless it leaves some too. A draft forgets the mark, as
  `read=all`.
- **Rejected**:
  - The next lens that warns in turn: the turn is counted by runs, so
    that lens would be asked again at the next push.
  - Asking the lenses that left them first at every push, as `failed=`
    does: the lens in turn would lose its push for commits it can read.

## Amendment (2026-10-21, ADR-0051 cut 4: no fix round for nits)

[ADR-0051](0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-4-no-fix-round-for-nits):
619 nits shown in four weeks cost 93 rounds, about half acted on.

- **What asked a round**: every finding, nits too, was a comment on its
  line, and the summary comment said "reply to each, or resolve it,
  there". Each nit was a conversation to answer, new ones on each push
  a lens read; under the forge's "conversations resolved" rule, each held
  the merge.
- **A nit is on no line** now: the summary comment lists it last, under
  **Nits**, "for information: no reply, no fix asked". One beside an
  important finding on its line is named in that finding's row.
- **Nothing is asked of what warns**: the summary says what blocks stands
  until a commit fixes it, and what warns asks nothing. An important
  finding stays on its line, whatever its lens.
- **Unchanged**: what blocks (`ai-findings`), the judge, a block standing
  until a commit answers it, the lenses a push reads.
- **A team wanting important findings to hold the merge** turns on the
  forge's own rule: GitHub's "Require conversation resolution before
  merging", GitLab's "All threads must be resolved".
- **Rejected**: the tests and intent lenses' important findings off
  their lines too. ADR-0051 keeps important findings as conversations a
  team may make hold; a lens set per project would need a setting.

## Amendment (2026-10-28): a block's lens reads a commit to its file

- **What was wrong**: on a pull request, correctness blocked on a line
  of one file. The fix push changed that file, its quoted line kept, on
  the turn of a lens that warns. The verdict's run asked no lens and
  recorded the three commits: correctness never read them, and the block
  held until its line changed. That is the outcome the [#326](https://github.com/JN0V/workline/issues/326) amendment
  rejected.
- **The lens of a block that stands is asked** on a push whose commits
  change its cause's file, whosever turn it is, beside the lens in turn.
  It reads those commits; not finding the cause again, or its judge
  saying no, the block goes.
- **Cost**: one call on the pushes touching a blocked file only; a push
  elsewhere asks nothing more, the block standing.
- **Unchanged**: the turn, a run told its lenses (`lenses=`), a block
  quoted from an issue, which stands until its lens reads the issue
  again.
- **Rejected**: the lens that blocks asked every push (the call a push
  the two runs' amendment rejected); its block lifted on any commit to
  its file, unread (a commit there need not answer it).

## Amendment (2026-11-04, #1039): the reviewer resolves what the code answers

- **What was wrong**: on a trial copy whose main requires every
  conversation resolved, two warns findings stayed open on their lines
  after the developer's fix round. The fix was green and its auto-merge
  on; nothing resolved them, nothing said they held it.
- **The reviewer resolves its own thread** once the code answers it, by
  the rule a block goes by: its line no longer at the head, or its lens
  reading the file again and not finding it (a test file touching it,
  for the tests lens). The run proposes the thread ids beside its
  summary comment; the applying job resolves them.
- **Never a person's**: a thread a person opened, or answered in, stays
  theirs to resolve.
- **`follow` says what holds**: auto-merge on, checks green, not merged,
  the base requiring conversations resolved: each open one, linked.
- **Rejected**: resolving every warns thread at once (a team turned the
  rule on to hold on them); resolving on the developer's word alone
  (the reviewer decides a finding is fixed).
- **A warning answered by the developer**
  ([#1050](https://github.com/JN0V/workline/issues/1050)): its lens may
  never read the file again, and the thread held a green fix with no
  end. A warning asks nothing: its thread is resolved once a round of
  the developer asked it, pushed a fix with its tests green, and the
  next run does not raise it again. A block still waits for the
  reviewer.
