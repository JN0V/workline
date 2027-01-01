---
type: reference
sources: [internal/runner, internal/base/intent, internal/runner/role, internal/runner/agent, internal/base/verdict, cmd/workline/report]
verified: agent:claude-code
checked: bf0254ca8
status: draft
---
# Role outcome — verdict and intentions

Part of the [role contract](role-contract.md): what a run ends with.

## Verdict

```yaml
status: pass | block | human | blocked-external
summary: One line a human reads first.
findings:
  - rule: internal-code
    where: commit a1b2c3d, subject
    message: "'AC-3' means nothing outside the project; say what changed."
final: false   # true: the block is not the agent's answer's, so it is not asked again
again: false   # true: a block the answer can mend, asked again even at promote-after 0 (once; the tester, three times)
```

Every run ends with a status; there is no run without one. `blocked-external`
means something outside the role failed — an expired token, a used-up quota, a
forge that did not answer. It is not the role's verdict on the work, and it must
never be read as one.

A `block` from `post` after the agent answered has the agent asked again,
with the findings as the reasons (docs/spec/model-grid.md), unless `final`:
`post` says the block does not come from the answer — a check that could
not run — and asking
again would change nothing, but grow the question with every finding.
Still refused once asked again, on an event whose steps all run
(`schedule`), the step passes, nothing of the proposal applied but what
`post` wrote in `out/on-block.yaml` to say why, each
refusal a warning ([ADR-0037, amended](../adr/0037-the-schedule-runs-every-step.md#amendment-2026-10-09-a-refused-proposal-is-said-not-failed)).
So is it on a merge request for a role whose `merge-request-ai` is
`ready`, refused once: never asked again, no stronger model
([ADR-0051](../adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md)).
A `final` block met once asked again is no refusal: it still blocks, and
the summary says it. A block marked `again` is asked again, with its
findings, for a role with `promote-after: 0`, once, the tester three
times: the tester's tests that do not pass the project's lint
([#964](https://github.com/JN0V/workline/issues/964)), do not build
(`build-broken`), or build with no report and no error a row reads
(`report-missing`, [#1192](https://github.com/JN0V/workline/issues/1192)),
run no test of theirs (`no-new-test`), hold a patch that does not apply
(`patch-unreadable`) or change a line of a test the base holds
(`test-line-changed`).

Findings map to SARIF, so the same verdict can be posted on GitHub or GitLab:
`--sarif` writes them for code scanning, `--code-quality` as GitLab's Code
Quality report, rule `<role>/<rule>`, on the file and line `where` names — at
the heading of its `#anchor`, else line 1. A finding that blocks is an
`error` (`blocker`), one at `warn` a `warning` (`minor`), one from a run
that passed, or of level `question` (a reviewer's question for a person), a
`note` (`info`). One whose `where` names no file — a
commit's subject, a folder, a gate's check — is left out: both formats need a
file, and `--json` still has it, as does `--summary`, the summary a CI job's
page shows (ADR-0035). On a merge request, `--sarif` leaves out the
documentalist's, the reviewer's, the inspector's and the gates' findings: code scanning
would open a conversation for each, whatever its level, which a base
requiring them resolved holds the merge on ([ADR-0047](../adr/0047-findings-on-a-merge-request-open-no-conversation.md),
[ADR-0049](../adr/0049-the-inspector-judges-the-new-findings-of-the-projects-tools.md)).
`apply --line --from-merge-request` shows the documentalist's as the
annotations of a check (`notice`, `warning`, `failure` as `note`,
`warning`, `error`), the reviewer's are its review, the inspector's its
comment; `apply --gates`, the
gates' new findings, as another check's annotations and one comment
([gates](gates.md#shown-on-the-merge-request)). A gate's new finding in
`--code-quality` is its tool's rule, level and fingerprint. `route --verdict <file>` writes the line's verdict
on the head it judged — its status, each step's, the findings — which
`follow --verdict` keeps for the merge policy (ADR-0042).

### Warn before block

A new rule is not trusted on day one. A project sets how hard each rule bites:

```yaml
roles:
  committer:
    enforce:
      internal-code: warn        # warn | off | block (default: the role's level)
```

The engine recomputes the status from the findings: a `block` verdict whose
blocking findings, one at least, are all set to `warn` or `off` becomes a
`pass` that shows what is left; a block with none to lower — no finding, or
warnings only — stands. A finding its role gives as a warning (`record-unread`) never
counts as blocking; `block` leaves a rule at its role's level, never raising a
warning ([#99](https://github.com/JN0V/workline/issues/99)), but for the
reviewer's `internal-code`, whose `block` there blocks as its setting
does: a warning by default now, block was its default before. A role that
decides on its findings before its verdict reads them at these levels first:
the reviewer's rules hold its lenses only while one still blocks
([#550](https://github.com/JN0V/workline/issues/550)). Rules start in `warn`,
and move to `block` once the false positives are gone.

A rule can also be adopted on existing code without fixing all past violations
first: the violations present today are frozen in a baseline, with a date. Only
new violations block; once the date passes, the frozen ones block too. *Not
built yet.*

## Intentions

The agent never acts. It states what it wants done, and the engine does it — or
refuses. The catalogue is closed and belongs to the engine:

| Intention | Effect | Applied |
|---|---|---|
| `commit-message` | replace the message being written; the engine adds the role's `Workline-Role` and each `Workline-Model` to its trailers, which the agent may not write (ADR-0046) | locally |
| `patch` | a unified diff, applied as its lines read (agents get hunk counts wrong), which may create a file (`--- /dev/null`) or delete one (`+++ /dev/null`), or `{file, content}` to replace one file, its missing folders made (#989); limited to `duties.writes`, every path whole; never a rename, a copy, a mode changed, an executable deleted, a link — written or written through — nor a binary patch; an executable's text edited keeps its mode (#1330), a new file may land executable | locally, as a merge request of its own (`--open-merge-request`, the default of `route issue` and `route reconcile` with a forge; on an issue without it, a role that writes `out/merge-request.yaml` has nothing applied, `merge-request-not-opened`; its key, title and body as the role writes them in `out/merge-request.yaml` (a title past what a squash leaves within the committer's subject replaced by the role's own, the one proposed said in the body), a draft with `draft: true`, the tester's; `record: {sticky, body}`, the role's record kept on it once opened, in workline's own comment); `from: <commit>`, the commit its branch starts from, the developer's on the tester's Draft; `merged: <commit>`, a commit of the base merged into `from` first, the engine's own merge, when the Draft is behind ([#1941](https://github.com/JN0V/workline/issues/1941)); `commits: [{message, files}]`, the files in commits apart, the rest in the last under `message:`, else the title (the developer's subject, #736), `unopened: [label or comment]`, applied when it does not open for a reason other than a forge out of reach or a person's branch, `{why}` in a comment's body replaced by what failed (the developer's claim given back, #856); or, on a merge request, as a diff in one comment there, never on its branch — but the role's own branch (`workline/<role>/…`) when `out/merge-request.yaml` says `push: <message>`: committed on top, pushed without force, the working tree at its tip (the tester's rewrite, ADR-0055); with `merge: <commit>` and `tree: <tree>`, a merge of the base committed with that tree, its objects read from the run's `out/merge.bundle` when the clone that applies lacks them, as a CI job apart does ([#1704](https://github.com/JN0V/workline/issues/1704)); `ready: true` there marks that merge request, a draft from the role's own branch, ready for review, after the push and before its comments (the developer's Draft made green, #969); `describe: true` beside `body:` there rewrites that merge request's description to `body`, the role's own branch only, after the push and before its comments, a forge that cannot said as `not-described` (the developer's, at each round's end, [#2572](https://github.com/JN0V/workline/issues/2572)) |
| `comment` | a comment on the issue or merge request; `{body, sticky: key}` keeps one comment, edited on each run (with `update-only: true`, never opened): on a merge request, one workline's own account wrote, another's carrying its marker left and its own posted after it, `update-only` or not (ADR-0051); on an issue, the role's by its marker (ADR-0038); `issue: n` puts it on that issue instead, `{body, issue: n}`, exactly, a new comment there, one the forge mails (a person asked, [#2352](https://github.com/JN0V/workline/issues/2352)), any other shape without `sticky` refused, a sticky comment needing its key; `{body, thread: id}` replies in that conversation on a line of the merge request (the tester's answer to an objection, ADR-0055); a line starting with `/` is escaped, never a GitLab quick action (ADR-0038); beside a sticky comment on a merge request, `review: {head, body, comments: [{path, line, key, body}]}` posts each comment on its line first, in the forge's own review — GitHub's pull request review, event `COMMENT`; GitLab's discussions —, never approving nor asking for changes; a comment whose `key` a thread not resolved holds is not posted again; one with `nearest: true` (an objection to a frozen test) on a line the merge request's diff does not show goes on the nearest line of its file the diff shows, its text saying its own line; any other on such a line, one whose file the diff shows no line of, or one the forge refuses (`line-comment-refused`, a warning), goes in full into the sticky comment's review region, from `<!-- workline:review -->` to `<!-- workline:review-end -->`, with why, the region also linking to the review; what the role wrote in the region, each comment in full, is for an engine that posts none, which leaves it; never a failed run (#277); beside a sticky comment, `resolve: [id, …]` marks the role's own conversations on the merge request's lines resolved, by thread id, those the code answers now — a forge resolving none, or refusing, said (`thread-not-resolved`, a warning), never a failed run (#1039); `read: <record>`, the reviewer's or the inspector's record as its run read it, merged with the one the comment holds when written, a run applied since having written it (#375, #580); the body names the head and the CI run it is at (`<!-- workline:at head=… run=… -->`): a comment naming a later run keeps its text, the run's record merged into it (#598); both read from the comment workline's own account wrote, never another's, nor one another edited last (ADR-0051, step 9) | forge; `local` keeps a comment on a line as a comment of its own |
| `label` | add or remove labels; `issue: n` on that issue instead of the merge request | forge |
| `issue` | report a problem without fixing it: found outside the task, or one only people can settle (code disagreeing with a spec); `{title, body, sticky: true}` keeps one issue on the forge, its body rewritten on each run (with `update-only: true`, never opened), from a role's own code only: an agent's answer with `sticky` or `update-only`, whatever its value, is refused whole (`intention-refused`); `{title, body, at: {path, text}}` opens one once, through the one way every role shares (docs/spec/backlog-acts.md, "Opening issues"): the engine keys it from the line `at` quotes (else its title), looks in the issues open and closed, opens none for a subject held, at most `issues-max` a run, labelled `needs-triage`, the role named, with the product owner's state comment naming the file and the commit (ADR-0018) | forge (`forge: local` keeps it in the clone); refused without one |
| `close` | close an issue as a duplicate (`duplicate-of`) or obsolete, its evidence quoted from a file or an issue, or as not planned (`not-planned`), always proposed; done, proposed or dropped by the engine — obsolete announced on the issue first, closed by the engine days later on silence and a second judge's yes (docs/spec/backlog-acts.md, ADR-0024) | forge |
| `keep` | keep an issue announced obsolete open: its label off, its evidence recorded, never announced again on it (docs/spec/backlog-acts.md) | forge |
| `open` | open an issue from a file's item, its text quoted, once (docs/spec/backlog-acts.md, "Importing a file") | forge |
| `skip` | when importing, an item of the file not opened, by its lines, and why: `done` (the words that say so quoted), `held` (the issue that holds it) or `not-item` (why); the engine checks the reason and puts it in the import's map (docs/spec/backlog-acts.md, "The map"; ADR-0030) | never: kept in `out/skips.yaml`, read by the import |
| `milestone` | put an issue in a release's milestone, created if none is open (docs/spec/backlog-acts.md) | forge |
| `order` | set an issue's priority, one label of `workline:priority/1` (the most pressing) to `/4`, or of the family the project keeps it in, its settings asking; a priority a person set is kept (docs/spec/backlog-acts.md, "Ordering") | forge |
| `effort` | the engine's, split from an `order` carrying `effort: 1` to `3` (Low, hours, to High, weeks): set once, only where empty, on code the run read (docs/spec/backlog-acts.md, "Ordering") | forge |
| `kind` | set an issue's kind label, `bug`, `feature` or `task` as the project names them, where no kind label is; a label a person put since the run read it is kept (`kind-kept`) ([the kind](../../roles/product-owner/docs/kind.md); ADR-0039) | forge |
| `size` | grant an issue the size tier `large`, `{issue, tier, why}`: every size target of its runs ×2; a label a person took off is not granted again; `x-large` is a person's ([ADR-0064](../adr/0064-size-is-a-target-not-a-wall.md)) | forge |
| `sources` | name the code an issue is about, a line of it quoted; the issue is read again with it (docs/spec/backlog-acts.md) | forge |
| `refine` | add the sections an issue lacks — Scope and its files, Verification, Need and Validation as drafts, a real example or a bug's steps to reproduce as drafts too, never required — in the reader's order, never rewriting one there; a role's text on top taken into the Need draft, a draft saying again what is above it left out (ADR-0039, amended); on an outsider's issue, proposed to its reporter in a comment until a person agrees (docs/spec/backlog-acts.md, "Refining to ready") | forge |
| `ready` | move an issue to `ready`, once the engine finds its Need, Validation and Scope there — a person's text on top standing for a Need — and none a draft — or the drafts accepted with the label `workline:accepted`, or unanswered past `acts.ask.wait`, taken as written (ADR-0060), or taken on a person's answer the `ready` quotes; an outsider's is proposed, unless accepted | forge |
| `unready` | move a ready issue back to refine (`workline:ready` off, `workline:to-refine` on), its reason in the role's one comment; done alone, proposed only where a person undid one (docs/spec/backlog-acts.md, "Refining to ready"; ADR-0059, amended) | forge |
| `unblock` | move a blocked issue the task says is read again out of Blocked, `to` refine or the state it came from: every other state's label off, its reason in the role's one comment; done alone (docs/spec/backlog-acts/refine-blocked.md, "A blocked issue read again"; ADR-0059, amended) | forge |
| `blocked` | keep a blocked issue the task says is read again in Blocked, its reason said afresh in the role's one comment, `person: true` when only a person can lift it; nothing moved | forge |
| `ask` | ask an issue's reporter what is missing; again only after an answer, a repeat the agent's to judge, `acts.ask.rounds` rounds then a person: three at `normal`, two at `cautious`, the role's default; on the issue (ADR-0021) | forge |
| `assume` | a question unanswered past `acts.ask.wait`, or asked in the same run where it is `0`, taken as the role's best answer: written under the issue's Assumptions, never in a person's section, said in its comment; done alone where the delay allows (docs/spec/backlog-acts/refine-questions.md, "A question nobody answers"; ADR-0060) | forge |
| `split` | break an issue too big to be one need into 2 issues or more, each with its Need, Validation and Scope, opened through the one way and linked to it — a sub-issue, a GitLab task, or a task list in its body; never split twice (docs/spec/backlog-acts.md, "Splitting") | forge |
| `rename` | set an issue's title; a title a person set after the role's is kept (docs/spec/backlog-acts.md, "Renaming") | forge |
| `depend` | name the open issues an issue waits on (`blocked-by`): the forge's own relation, or a line in its body; never a cycle, a person's link kept (docs/spec/backlog-acts.md, "What an issue waits on"; ADR-0028) | forge |
| `undepend` | take off a link the role set (`blocked-by`), its blocker still open: always proposed to a person; a closed blocker's link the engine takes off itself, a person's never (ADR-0028) | forge |
| `verification` | the engine's, never the agent's: the tester's test plan written as an issue's Verification, `{issue, text}`, its own rewritten, another's kept ([ADR-0066](../adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md)) | forge |
| `handoff` | name the next role and why | engine |
| `note` | a message for the human, nothing else; the documentalist's may name the doc it is about, `{doc, text}`: a doc a note names is not vouched for in that answer (roles/documentalist/docs/judge.md, "Moving `checked`") | report |
| `finding` | a lens's answer (role contract, "In parts"): `{lens, severity, title, why, cause: {path, quote}, symptom, fix, seen, claim, decision}`, `severity` `important` or `nit`, `lens` the one that found it, read when the lenses are asked together; `claim` the author's words a lens that `cites: claim` quotes; `decision` the question for a person, for a choice that is no defect, a key of the finding, never an item of its own; a cause's `path` `#4` for the issue the change closes; the engine finds each quote again, and tells the change's from the rest by where the cause lies (ADR-0020) | never: read by the reviewer's `pre` |
| `triage` | the inspector's answer (role contract, "In parts"): `{finding, matters, fix, false-positive, why, order}`, `finding` the id the task gives a gate's new finding (`t1`), `why` only with `false-positive: true`; one the task says was triaged before (`r1`), `{finding, order}` only; never the gates' verdict (ADR-0049) | never: read by the inspector's `pre`, which keeps each by its finding's fingerprint |
| `claim` | a part's answer about a passage of the question (role contract, "In parts"): `{lines, status, quote, source: {path, lines, quote}, why}`, `status` one of `contradicted`, `partial`, `supported`; or, beside a `patch`, why it takes words out | never: read by `pre`, which puts the parts' claims together, or by `post` |
| `read` | a judge's ask, when its question lets it read (role contract, "A judge that reads"; ADR-0045): `{path, lines}`, `{name}` or `{grep}`, each with `why`, in place of its verdict | never: served by `pre`, at the commit judged, and the judge asked again |
| `quote` | the lines a judge's no rests on, `{path, text}`, beside its note | never: found again by `pre` before a finding is dropped |
| `scenario` | the intent lens's answer that a scenario of the issue's Validation is done: `{scenario, code: {path, quote}, test: {path, quote}, reason, issue}`, the scenario's name as the issue writes it, `reason` why no test can check it in place of `test`, `issue` (`#4`) when the change closes several; the engine finds the code and the test again at the head; on a run reading the whole change, a scenario shown by nothing found again, nor found missing, becomes an important finding, judged on the whole change: the files `ignore` leaves and workline's own last commits, which the lenses never see, too | never: read by the reviewer's `pre` |
| `covers` | the tester's agent's word on a scenario: `{scenario, tests}`, the ids of the tests that check it as the report names them, or `{scenario, reason}`, why it needs no new test ([ADR-0065](../adr/0065-code-only-what-converges-language-knowledge-in-packs.md#4-the-agent-says-which-test-covers-which-scenario)) | never: read by the tester's `post` |

A role that needs another intention asks for it to be added here; it does not
invent one. Intentions that reach the forge can be applied by a separate step
(`--no-apply`, then `workline apply`) that holds the write token and no AI key.

## Stay on the task

Working on one thing often reveals a bug somewhere else — in a module the same
people own, but with another responsibility. Fixing it on the spot mixes two
changes in one review, one commit and one release note, and the second fix gets
none of the attention it deserves. So a role reports it and moves on.

- A run can carry a **scope**: the paths or modules the task is about, taken
  from the issue, the spec or the command line (`--scope`; only the command
  line today).
- A `patch` touching anything outside the scope is refused at apply, like a
  write outside `duties.writes`.
- What the agent found there becomes an `issue` intention: what is wrong, where,
  how it was noticed, and the task it was found during. The applier searches
  open issues first, and comments on a matching one instead of opening a
  duplicate.
- The fix happens later, as its own task, through the normal line.

The committer applies the same rule to messages: several messages proposed for
one commit are refused, with a note to split the commit instead.

## No AI

When `--ai none`, or when the agent fails, the run still completes: `post`
runs on the role's own proposals alone, and `without-ai` states what that
means. *Not built: no role sets `without-ai`; each role's `post` decides on
its own today, its `role.yaml` saying how in a comment. And when
the agent could not be reached and `post` does not pass, the run ends
`blocked-external`, not `block`.* Its login refused (a 401), the run
ends `blocked-external` whatever `post` says, and no agent is asked
again in that process.

- `block` — the check failed and only a human can fix it; the verdict says how.
- `report` — the work is left as a note or a TODO for a human.
- `pass` — the AI would only have improved something already acceptable.
