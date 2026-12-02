---
sources: [roles/reviewer/role.yaml, roles/reviewer/prompts/instruction.md, roles/reviewer/prompts/policy.md, roles/reviewer/prompts/lenses, roles/reviewer/code]
checked: e81df7b34
verified: agent:claude-code
---
# Reviewer — the quotes, and whose finding it is

Part of [a run on code](run.md): steps 5 and 6.

## 5–6. The quotes, and whose finding it is

### 5. The quotes

The engine finds each cause again, spaces and line breaks aside: in
the file at the head of the range, among the lines the change removed,
or in the issue it names (`#4`, the change's); a symptom, in its file; a
claim, in what the author said.

- A file moved, quoted on its old path, is found on its new one.
- Not found: dropped, said (`finding-unfounded`).
  - Except an important one quoting a file the change touches: kept for
    its judge, said (`finding-misquoted`). The judge reads the quote said
    not found, the file at the head and the change to it (200 lines at
    most); kept, the finding is on the change, on no line.
  - Its symptom not found: left out, the finding kept on its cause.
- Two on one line are grouped, never one dropped
  ([#229](https://github.com/JN0V/workline/issues/229)).

### 6. Related or not

- **The change's**: a cause on a line the change added or removed, or
  on a kept line within three of a removal (a hunk taking away more
  lines than it adds, [#224](https://github.com/JN0V/workline/issues/224)).
  Its author's: an important one on that line, a nit in the summary.
- **A removal's reach**
  ([#357](https://github.com/JN0V/workline/issues/357)): a kept line
  further down is the change's too when, in the same function, it uses
  a name a removed line tested or assigned (`if p < 1` removed, then
  `from := (p - 1) * size`). Its comment goes where the removal shows.
- **A claim it does not hold**
  ([#1415](https://github.com/JN0V/workline/issues/1415)): a finding
  of the claims lens is the change's wherever its cause lies, a kept
  line below the lines it added too; on a line the diff does not
  show, it stays in the summary.
- **Elsewhere**: an issue, once, labelled `needs-triage`, with the
  product owner's state; never on the merge request. Its key is the
  file and the cause's line; an issue open or closed holds it, none
  opened ([ADR-0018](../../../docs/adr/0018-the-product-owner.md)). A
  nit there is left, counted.
- **Written for a person first**, as the product owner writes
  ([writing an issue](../../product-owner/docs/writing.md)): what a
  person sees (the lens's `seen`), then the cause, the line and the
  fix folded, then one line, "Found by the reviewer role while
  reviewing ccffcb2, outside that change." The lens and the judge's
  verdict are hidden in the body.
- **A decision for a person**
  ([#126](https://github.com/JN0V/workline/issues/126)): a finding
  holding `decision` — a trade-off, a design choice, what the issue
  leaves open — is a question, not a defect.
  - Its cause found again, in the change or its issue, else dropped,
    said; never an issue.
  - Never important, never judged, never blocking; one a line (in an
    issue, one a quote); `questions-max` a run, the rest counted.
  - Asked in the summary comment under **Questions for a person**, one
    line each, its cause quoted; locally, `decision` (`question`).
  - A reply on the merge request is enough: the reviewer does not wait.
- **A finding beyond the author's bounds**
  ([#2490](https://github.com/JN0V/workline/issues/2490)): an important
  finding on a file the author may not change — what CODEOWNERS lists
  (or, with none, the agent files), the CI's or a gate's files, read at
  the base as the developer's own bounds are — goes to a person when the
  line's agents wrote it. A file a person changed (no `Workline-Role`
  trailer, no engine identity on its commits: the developer's own rule),
  or any file of a change all a person's, is theirs: its finding blocks.
  - Judged as any other, its judge told the author's bounds; never a
    block, whatever the judge says, and a block of a review before on
    such a file stands no more.
  - Listed in the summary comment under **For a person**; locally,
    `for-a-person` (`question`). Left out of the findings record the
    developer's round reads: no round for it.
  - The lenses and the verifier are told the author's bounds; a part
    the issue's Scope leaves to a person is a `decision`, not a defect.
