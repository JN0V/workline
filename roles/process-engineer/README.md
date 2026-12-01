# Process engineer

```mermaid
flowchart LR
  when["<b>When</b><br/>once a day<br/>schedule"]
  role(["Process engineer"])
  reads["<b>Reads</b><br/>the day's runs, open issues,<br/>the wake script, the sample"]
  out["<b>Lands in</b><br/>at most two issues<br/>comments on open ones"]
  po["<b>Decides</b><br/>the product owner,<br/>then a person"]
  when --> role --> reads --> out --> po
```

For people: what the role does and how to set it. The AI never reads this
file. All roles: [docs/roles.md](../../docs/roles.md).

**Does**:

- reads, once a day, the line's run records of the day, and finds its own
  failures: a step looping without moving its issue, runs dying on a
  quota, tokens spent on a delivered issue, issues waiting on each other;
- opens one issue a failure, Need (who it hurts), Example (the runs by
  id, their count, their tokens) and Validation, as
  [writing an issue](../product-owner/docs/writing.md) says; at most two
  a run (`issues-max`);
- comments the new evidence on an open issue that already covers a
  failure, instead of opening a second one;
- asks, when the same kind of failure had two fixes merged in two weeks,
  whether the mechanism should be replaced, and by what;
- proposes moving a part of a role to code on the three conditions of
  [ADR-0070 §4](../../docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md#4-when-a-part-moves-to-code),
  and code back to a prompt when runs had to work around it; itself
  included;
- posts, on a change it proposed once merged and run for its window, the
  measure before and after, or says it unavailable.

**Does not**:

- change anything: no label, no pull request, no patch, no setting; its
  issues go through the product owner like any other (the engine labels
  them `needs-triage`, as any role's finding);
- invent evidence: without the day's run records in its task, it opens
  and comments nothing, and says in a note which inputs it was not given;
- run alone: it is [ADR-0068](../../docs/adr/0068-the-line-steps-back-on-its-own-drift.md)'s
  step 6; [ADR-0019](../../docs/adr/0019-the-line-evaluates-itself.md)'s
  report issue and pause are not built.

## When, what it costs

- **When**: on `schedule`, the nightly gardening, where the project
  routes it in `.workline/config.yaml`; not routed as shipped.
- **Outputs**: up to two issues, comments, a note.
- **Without AI**: nothing is judged; the run reports what it skipped.
- **Cost**: one agent call a day.
- **Status**: planned; [where it stands](docs/status.md).

## Settings

- **`issues-max`**: the issues a run opens at most, 2.

## More

- [Where it stands](docs/status.md): what is built, what is missing.
- [ADR-0070](../../docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md):
  a role made of files only, on the shared `pre` and `post`.
- Research: [stepping back](../../docs/research/stepping-back.md),
  [diagnosing a role](../../docs/research/diagnosing-a-role.md).
