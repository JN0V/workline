# The adversarial review loop: grades, rounds, stepping back (2026-12-06)

**Question.** The maintainer used the BMAD Method heavily: an
adversarial review, looped (fix, review again) as long as a finding was
critical or high, and the five whys past five loops. It worked rather
well for him. The method changed a lot since. What does it do today,
and what would its grades and its loop change in workline's reviewer
and review rounds, within
[ADR-0078](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md)?

Its reviewer's questions and evidence rules are in
[single-reader-review.md](https://github.com/JN0V/workline/blob/feat/reviewer-one-reader/docs/research/single-reader-review.md),
on the branch of [#2760](https://github.com/JN0V/workline/pull/2760).
This page covers what that one leaves: triage and grades, the loop, its
stop, the step back.

## Conclusions

1. **Its grades are no longer what the maintainer recalls.** At v7.2.0
   a finding is `high`, `medium`, `low`, `false` or `maybe-false`; no
   `critical`. The lenses are forbidden to grade; one triage step
   verifies each claim in the code first, then grades.
2. **Only one line matters in its process: `low` or not.** Its own
   words: "`high` and `medium` only affect the sorting order". workline's
   `BLOCK` and `WARN` already draw that line.
3. **What it has and workline lacks is the grading rule**, not the
   grades: the harm of one occurrence, never how rare, how hard to fix
   or how old; a harm named or no grade; a sentence of evidence for
   each verdict, the dismissed ones included.
4. **Its loop is shorter than the maintainer's practice.** Fixes are
   applied once and verified, not reviewed again by default. A second
   review is recommended by a count (a `high` fixed, or two `medium`).
   Its docs say a third pass that still finds serious problems means
   the cause is upstream. Its unattended build halts past 5 repair
   loops, "non-convergence"; its loop runner stops at 3 review cycles.
5. **It has no five whys in the loop.** Five whys is one of 48
   elicitation methods a person may ask for. Its step back is a halt
   with a reason, routed by where the cause is: the intent (a person
   answers, the product owner writes it in the ticket) or the plan (the
   code is derived again).
6. **workline already steps back, earlier than the maintainer did**:
   the five whys at round three, a person past five disputes, ten
   rounds of any kind
   ([the developer's rounds](../../roles/developer/docs/review-loop.md#rounds-five-disputes-the-five-whys-at-three)).
   The brief said nothing steps back: wrong.
7. **What workline's step back lacks is a consequence.** The developer,
   a party to the dispute, writes the whys; the engine checks their
   form and posts them; I found no code that acts on the action they
   name. On [#2721](https://github.com/JN0V/workline/pull/2721) the
   whys ran at round three, rounds four and five each still had two
   points asked, and the issue was blocked at round six. Its cause was in the
   issue: runs CI cannot do
   ([why the roles judge badly](course-to-v1-2026-12/10-why-roles-judge-badly.md)).
8. **Recommended**: the grading rule in the reader's instruction
   (R1) and the step back routed by its cause (L2), each measured held
   out. Not recommended before V1: grades the engine acts on (R2).

## What it does today

Read on 2026-12-06 at tag v7.2.0 (released 2026-12-04), with its docs
site and its loop runner: the sources, the review, the loop, the step
back and the other roles, quoted, in
[what it does today](adversarial-review-loop-2026-12/what-it-does-today.md).

## Against workline

| Theirs, v7.2.0 | workline today | Gap |
|---|---|---|
| `high` or `medium`, caused by the change | a finding that blocks; `BLOCK` on [#2760](https://github.com/JN0V/workline/pull/2760) | none in structure |
| `low` kept | a finding that warns; `WARN` | none |
| `false`, rejected with its reason | the judge's drop; `DROP C<n>` at a new head | first-pass dismissals are not shown on the arm |
| `decision_needed` | a question for a person, which neither warns nor blocks ([the verdict](../../roles/reviewer/docs/verdict.md)) | none |
| `defer` to a ledger | "a defect that was there before" holds nothing, and is not kept | the finding is lost |
| the harm of one occurrence, named | "what holds a merge in this project", a list of cases | no rule for a case off the list |
| `carried` | a block stands until a commit answers it; `KEEP C<n>` | none |
| second review on a count; third pass means upstream | every push is read; five whys at round three | none |
| halt past 5 repair loops | blocked past 5 disputes, 10 rounds of any kind | none |
| cause routed: intent, plan or patch | the whys' action has a kind (`issue`, `test`, `doc`, `code`, `decision`); nothing reads it | the step back changes nothing |

The maintainer's own rule (loop while critical or high, five whys past
five) is, in workline's words: rounds while a finding blocks, the whys
at round five. workline asks them at three, which is also where their
docs place the upstream cause.

## What ADR-0078 allows

- **[§12](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#12-the-principles-for-this-period)**
  refuses a step that adds a state, a marker, a setting or a rule
  code. Words in a role's instruction add none.
- **[§2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)**
  lets the engine give a fact it alone knows (a round's number), and
  names the developer's arm: "asks it cannot do go to who can"
  ([#2573](https://github.com/JN0V/workline/issues/2573)).
- **[ADR-0077](../adr/0077-each-decision-where-it-can-be-proven.md)**:
  the grade and the cause are judgement, in a prompt, proven held out;
  the count and the hand-off are mechanics, in tested code.
- **Any other change of plan** is an amendment the maintainer accepts.

## Options

Each is measured as an arm against the one before it, on the sealed
held-out set, 3 runs
([the amendment of 12-06](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-06-three-runs-to-measure-six-to-decide)).

### For the reviewer's arm

- **R1. Grade by the harm of one occurrence, in the instruction.**
  - Changes: each `BLOCK` names the harm; a point whose harm cannot be
    named is a `WARN` or nothing; rarity, fix cost and age never count;
    one line for a case the list does not hold.
  - Cost: about ten lines of `verify.md`; no code, no amendment.
  - Measured: held-out score and recall on send-backs against the arm
    without it; clean changes no worse.
- **R2. Three grades the engine acts on** (block on `high` only, the
  person shown the rest).
  - Changes: a grade in the answer's form, parsed; a threshold.
  - Cost: a rule of form and a setting, so an amendment to §12; and
    their own text says only `low` or not changes anything.
  - Measured: as R1. Risk: recall on send-backs is the reviewer's
    weakest measure (0 of 9 on 12-04), and a higher bar lowers it.
  - Not before V1.
- **R3. Keep what predates the change**, for the product owner.
  - Changes: a `WARN` marked as older than the change becomes a
    proposed issue.
  - Cost: a new act between two roles; after V1, or an amendment.
  - Measured: such points a week, and how many the person accepts.

### For the loop

- **L1. Tell the cause's place in the whys, words only.**
  - Changes: the round's text asks, at round three, whether the cause
    is in the code, the test or the issue; when in the issue, "change
    nothing, say so".
  - Cost: a few words in the developer's round text; no amendment.
  - Limit: the rounds still run to five.
  - Measured: on replayed looped pull requests, the share of whys
    naming the cause a person named later.
- **L2. A step back that routes.**
  - Changes: at round three, whys whose action is `issue` or
    `decision` end the rounds; the issue goes where a dispute ends
    today
    ([ADR-0059 §6](../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#6-disagreements-end-at-the-product-owner-then-blocked)),
    three rounds sooner, the product owner re-slicing or asking.
  - Cost: one tested branch on a kind the engine already parses; the
    sentence posted states the fact ("the five whys name the issue"),
    no judgement. No new state if it reuses the hand-off; inside
    [#2573](https://github.com/JN0V/workline/issues/2573), so no
    amendment. Outside it, one.
  - Measured: held-out developer cases that loop: rounds and fresh
    tokens before the hand-off, and "blocks after a person's answer"
    no worse.
- **L3. The whys by a reader outside the dispute.**
  - Changes: the reviewer's reader, told by the engine that a point is
    kept a third time, says what lets it come back; the developer no
    longer judges its own loop.
  - Cost: one fact added to the task, a few lines of instruction. The
    process engineer would fit better and is not built
    ([#89](https://github.com/JN0V/workline/issues/89)): after V1.
  - Measured: as L1, the reader's whys against the developer's on the
    same cases.
- **L4. The maintainer's counts** (whys past five).
  - Changes: the whys move from round three to five.
  - Not recommended: on #2721 rounds four and five added nothing, and
    their own docs stop at three.

## Unproven

- No option was run. The gap named in conclusion 7 rests on one pull
  request and on reading `roles/developer/code/review.go`; the whys'
  text of #2721 was not found on it.
- Which of their versions graded `critical` was not checked.
- Their loop runner's README still names v6 and a v7 preview; its
  defaults may differ on v7.2.0.
- Nothing here says their triage is right more often than one reader:
  they publish no such measure.
