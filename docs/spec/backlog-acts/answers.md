---
type: reference
sources: [roles/product-owner/code/acts/ledger.go, roles/product-owner/code/productowner.go, internal/line/issue/record/spec.go, roles/product-owner/code/acts/assume.go]
status: draft
checked: 8538d558
verified: agent:claude-code
judged-in-parts: ab42560
---
# A person's answers

Part of [Acts on the backlog](../backlog-acts.md): what a person does on an issue, and what the engine reads of it.

At each run, acts or not, with or without an agent, the engine reads on
each open issue what a person did since the last (ADR-0038):

| A person | The engine |
|---|---|
| labels it `workline:accepted` (either spelling; GitLab Free keeps it beside `workline::proposed`) | each act its state proposes, as recorded, done whatever its mode or cap — but a closing only advised, a proposal past its rounds, or a slip with no milestone to go to, left to a person — a closing as obsolete closed at once, no announcement nor second judge —, said "Accepted by @x" (the label's last setter, from the forge's label events; "a person of the project" when it does not say); its drafts made theirs and the issue moved to ready when complete; `workline:proposed` taken off by the role |
| comments, being its reporter or of the project, on an issue waiting on them | "revise": the issue read first, the agent told so; a `refine` rewrites the sections the role may rewrite (`acts.Own`: the Scope always, [ADR-0060](../../adr/0060-the-person-is-on-the-loop.md); the person's part while a draft, or a text as the role wrote it), never a person's Need or Validation; an answer to its question that settles its drafts, a `ready` quoting it takes them ([questions](refine-questions.md#a-question-nobody-answers)); 👀 on each comment read (`React`; GitLab's "already taken" is done); one line in reply (`<!-- workline:product-owner/reply=<id> -->`); `revisions` counted — one a run, whatever the comments; at `acts.ask.rounds` less one, a new comment is left to a person (`left-to-a-person`): its state's comment edited to say so (`left:` the comment's author), no new comment |
| takes `workline:proposed` off, without a yes | "not now": its proposals dropped, `aside` kept in its state with its body's digest, and what they wrote up to the label's removal heard with it (`heard`, from the forge's label events); nothing proposed nor done on it (`set-aside`) but the engine's upkeep — a `keep`, a closed blocker's link taken off, a slip moved — until its body changes or a counted comment comes; never a demotion |
| comments on an issue with nothing waiting on them — set aside, read and left, never read | each quoted, who and when; what their word decides is the instruction's alone; no 👀, no reply. One set aside, its body as it was then, is said "Brought back by a comment from @x on <day>" (its body changed, it is back for that, said as any other comment), the comment quoted, never "set aside": the agent treats it as any issue at its level — completes, proposes, moves to ready — unless the comment says otherwise ("not now", "leave it", "I'll do it"). Set aside, it is so no more once the run decides an act on it; nothing decided, it stays so, said in the summary (`set-aside`) |
| comments after an assumption the role took ([ADR-0060](../../adr/0060-the-person-is-on-the-loop.md#1-questions-time-out-as-lazy-consensus)) | each line under Assumptions marked "Answered by x on <day>", with no agent; then "revise", as above: what the role built on it rewritten |
| edits its body | read again; a section edited is theirs; a section the role wrote and they deleted (`deleted`) is never written again; a line they edit under Assumptions is their answer |
| closes it | its proposals settled; never reopened |

**Who counts**: the reporter and the project's people — GitHub's author
association of owner, member or collaborator; GitLab's members from the
Planner role (ADR-0023) — never a bot, an author the forge does not name,
nor a bare "+1" (`record.Counted`). Which comment is the role's is told
by its marker, never by its author: the role may write with a person's
token. Only their comments bring an issue back into a run (`heard`); a stranger's is given to the agent as context
when the issue is read for another reason. An act whose quote is found
only in a comment of someone who does not count is proposed, never done
alone (`outsider-evidence`).

**Weighing past a number**: from `proposals-weigh-at` issues waiting on
a person, a run still reads every issue; the agent is told how many wait
(`weighSays`, `proposals-waiting`) and weighs each new proposal: what a
person must decide now is proposed, the rest left with `later`. Silence
is never a yes. The label goes on those decided on first, then by
number: one the agent weighed in this run is labelled past the number,
said (`proposal-past`); one no agent weighed now — drafts carried from
an earlier run — keeps its proposal, said (`proposal-held`), labelled
once fewer wait: a guard against a flood of mails to a person
(`Plan.labelWithin`, #428).
Each issue labelled is named in the summary (`proposed`), whether this
run proposed on it or an earlier one, a draft or a migrated report's
record.
