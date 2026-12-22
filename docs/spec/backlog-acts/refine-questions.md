---
type: reference
sources: [roles/product-owner/code/acts/assume.go, internal/line/issue/record/backlog.go, roles/product-owner/code/productowner.go#Pre, roles/product-owner/code/productowner.go#waitSays, roles/product-owner/code/productowner.go#timedOutSaid]
status: draft
checked: 85cd9244
verified: agent:claude-code
---
# Questions that time out

Part of [Refining to ready](refine.md): a question or a draft no person answers, taken as the role's assumption.

## A question nobody answers

[ADR-0060](../../adr/0060-the-person-is-on-the-loop.md#1-questions-time-out-as-lazy-consensus):
a question unanswered for the level's delay is taken as the role's
assumption, written on the issue, and the issue goes on.

```yaml
- assume: {issue: 14, assumption: "CSV, as the other exports.", why: "No answer in 24 h."}
```

- **The delay**, `acts.ask.wait` (`record.Delay`): `never` at
  `cautious`, `24h` at `normal`, `"0"` at `enterprising`
  ([settings](../../../roles/product-owner/docs/settings.md#how-long-a-question-waits)).
  Counted from the question's comment as the forge dates it
  (`created_at`, `record.Unanswered`), never from the issue's last
  update; a comment after it, anyone's but the engine's, is an answer
  and cancels it. A forge that dates no comment: never timed out
  (`assume-undated`).
- **Told once**: past the delay, the task says so for that issue
  (`told` in the state); the line wakes the role on it once
  ([routing](../routing.md#once-a-state-the-record)). At `"0"`, the task
  asks an `assume` beside each `ask`.
- **`assume`** is done alone, at every level the delay allows, checked:
  a question waiting past the delay, or asked in this run at `"0"`; not
  taken already (`assumed` in the state, the question's round). Dropped
  otherwise: `assume-early`, `assume-waits` (`never`),
  `assume-nothing-asked`, `assumed-already`, `assume-empty`.
- **Written in the body**, under `## Assumptions` at its end, above a
  footer (`acts.WithAssumption`): "- Assumption taken on <day>, the
  question of <day> unanswered after 24 h: <assumption>." Need, Example,
  Validation and the builder's part are left as they are. Said in the
  role's one comment: "Assumption taken on #14: …. Answer here, or edit
  its line under Assumptions in the issue, to change it."
- **A draft is a question too**: a Need or Validation draft no person
  accepted, all that keeps the issue from ready (`record.OnlyDrafts`),
  waits the same delay, from when the forge says the issue got
  `workline:draft`, or a person's later comment. Past it, the agent is
  told once a wait (`State.DraftsTold`) and weighs them, told this is
  the one weigh: its `ready` takes them as written, its draft marks out,
  a line under Assumptions saying so, a Scope not confirmed in the code
  taken as written, its `why` naming the paths that are a guess; or it
  leaves them to a person: it asks again, its question saying what
  would not hold, or it proposes nothing on them. It offers no `note`:
  at a weigh none is posted. What it does not ready waits on a person's
  yes. Its `ready` goes alone, no `refine` beside it. A `refine` keeps
  its drafts as they are, unless the task gives them to it to rewrite;
  a draft that needs a change is given whole in a `refine` naming it in
  `correct`, with no `ready`: proposed on the issue, written at a
  person's yes.
  The engine readies nothing on the delay alone; with no agent it says
  the drafts wait for one (`drafts-wait-judgement`). At `cautious`, `ready` still needs a person;
  so does a draft whose issue's question waits with no answer nor
  assumption, but one the same run assumes: the question decides first
  (`assumable`; a `ready` is decided after the run's asks and assumptions).
- **A draft answered**: a `ready` that quotes a person's answer to the
  role's last question (found as below, `answerQuoted`) takes the
  role's drafts at once, whatever the delay or the level
  (`answerTakes`): their marks out, a line under Assumptions naming who
  answered and their words — "- Assumption taken on <day>, the Need and
  Validation drafts, written from @ann's answer: <words>." —, said in
  the role's comment. Its state dates no assumption (`assumed-at`): a
  later comment marks nothing answered. Nothing is taken on three facts the engine
  holds, each said in the `not-ready` and in the reply to the person
  (`Plan.Unready`): no person wrote the words quoted since the question,
  the body read as the run found it; the run gives an `ask` on the
  issue, whatever its mode or place, or one waits as a proposal; a
  draft of the role's the run's `refine` rewrote is not written in
  the issue, being proposed, dropped or kept — a person's section it
  gave, left as it is, is none. Whether the drafts say the answer,
  and which words are the person's last, is the role's judgement, taught
  in its prompt ([#3196](https://github.com/JN0V/workline/issues/3196)).
- **A product choice waits for a person**
  ([amendment](../../adr/0060-the-person-is-on-the-loop.md#amendment-2026-11-25-a-product-choice-waits-for-a-person)):
  a feature's delay is `never`, today at every level (`Delay.For`), and
  its question unanswered holds its `ready`, whatever run asked it, until
  a person's `workline:accepted` or their edit of the body (one the role
  did not write since it last read it) answers it. The role reads an
  answer wherever it was written
  ([ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)):
  its `ready` that quotes the words answering it (`quote: {issue,
  text}`) is taken once the engine finds them in a counted comment after
  the ask, or on a line of the body a person wrote or changed since the
  ask: never words there when it asked, nor words the line wrote. Its
  state keeps the body it asked on, `asked-on` (its digest) and
  `asked-lines` (its lines' digests); each write of the line since adds
  the lines it added there, so a person's line it writes around stays
  theirs ([#2790](https://github.com/JN0V/workline/issues/2790)). Never
  in the run that asks; on any
  issue, the agent told its question timed out takes no assumption and
  gives no `ready` on a choice the issue says is undecided or open, nor
  on a threshold it asked. Woken for it once, the
  line wakes it again only on a person's word.
- **A late answer**: a counted comment after the assumption
  (`assumed-at`) marks each line
  "Answered by <login> on <day>: their answer stands over it", the
  login bare, never an @ mention (`acts.WithAnswered`), with no
  agent, and is read as a person's comment on
  what the role proposed: its own sections rewritten, `unready` if ready
  and no longer true ([answers](answers.md)).
