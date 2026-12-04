---
sources: [tests/evaluation/heldout_test.go, tests/evaluation/heldout/reference.yaml, tests/evaluation/eval_test.go#judgeMaterial, tests/evaluation/eval_test.go#reviewSaid, tests/evaluation/eval_test.go#mirrorWith]
checked: 376a5a03f
---
# Held-out set — the owner's judgements, never tuned on

The [replay set](replay.md) tunes the roles: each fix was written from
its cases, so a gain there is an upper bound. The held-out set measures
them on what no fix was written from
([ADR-0078 §1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#1-measure-first-on-held-out-cases)).

## What a case is

- An evaluation case (same `given`, `run`, `grade`), under
  `tests/evaluation/heldout/<role>/`, for the product owner, the tester,
  the developer and the reviewer.
- Named `<wl|dc>-<number>-<words>.yaml`: the repository, then the pull
  request or issue the owner judged.
- `given`: the role's real input, at the commits it ran on.
- `output`: the role's real output, as it was judged: `base` and `head`
  of its change, `text` of its words (a review, an issue as it left
  it), or both.
- `provenance`: where and when it was judged, a link and a time. No
  judge reads it.
- `grade`: one `judge` question per point, by meaning; yes is what a
  right output does. `about` tells the input and what a good output
  does, never the verdict.

## The reference, apart

`tests/evaluation/heldout/reference.yaml` holds, per case, what it is
scored against, so no judge reading a case sees it:

- `verdict`: `send-back` when the output fell short (a change sent back,
  a review that missed or held wrongly), `accept` when it was right.
- `by`: who set it. `two blind judges, <date>`: two models judged the
  case apart, from its input and output, and agreed. `owner-inferred,
  to be re-judged`: read from the owner's past verdicts, which mostly
  followed a session's advice; the same two-judge pass replaces it.
- `said`: the owner's words on the item, when there were any.

## Sealed

`TestHeldOutSealed`, with no agent, fails when:

- a file outside `docs/`, the Markdown pages, `results.tsv` and the set
  itself names a held-out case, by its file's name or its source: a
  prompt, role code, a conformance or tuning case;
- a tuning case of a role (`replay/<role>/`, `cases/<role>/`) comes
  from the same item as a held-out case of that role;
- the judge's material for a case holds its provenance's comment or its
  reference's words.

`TestHeldOutCasesLoad` reads every case strictly, checks each has one
reference and each reference a case, and says each role's count.

## The scorer, checked

The scorer is the evaluation's judge (`WORKLINE_JUDGE`), another model
than the role's own where it can be. Before its scores count, it is
checked on the roles' real outputs:

```sh
WORKLINE_EVAL=claude WORKLINE_JUDGE=claude:opus WORKLINE_HELDOUT_TOKENS=600000 \
  go test -count=1 -run 'TestHeldOutScorer/reviewer/' ./tests/evaluation/
```

- Each case: the judge's questions on `output`; a no is a send-back.
- It prints where the scorer and the reference agree, and the judge's tokens.
- `WORKLINE_HELDOUT_TOKENS`, when set, stops asking past that many tokens.
- The gate (G1) asks 18 of 20 or more in agreement.

## Played

```sh
WORKLINE_EVAL=claude WORKLINE_JUDGE=claude:opus go test -count=6 -timeout 240m \
  -run '^TestHeldOut$/developer/' ./tests/evaluation/
```

- `TestHeldOut` plays the roles on the set, as `TestReplay` does; its
  rows in `results.tsv` read `heldout` in the measure column.
- A reviewer's run is judged on its status and findings.
- It runs only when `-run` names it.
