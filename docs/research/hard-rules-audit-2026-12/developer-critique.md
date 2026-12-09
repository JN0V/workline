# Developer: a critique of the audit

An independent critique of [the developer's audit](developer.md), part of [the hard-coded rules on each role, audited](README.md) (2026-12-08). Written by a run other than the audit's, which checked each recommendation against the code.

Read at `d6ed7459e`; every cited `file:line` matches the code within a few lines, except the citation errors noted. Not checked: [ADR-0067](../../adr/0067-a-role-request-behind-main-merges-main-in.md)'s rationale, the phase-2 branch, the tester's side of B8/C2, any firing counts. No held-out points read.

## Per recommendation (LOOSEN / DELETE)

- **A2** (linked pages, no CODEOWNERS): DISAGREE. With no CODEOWNERS this is the only fence on pages agents are told to read (`internal/steer/steer.go:48-75`), and merge policy can merge with no label. No firing found, so the gain is speculative. Lighter: drop only "a linked folder, all of it", and have doctor suggest a CODEOWNERS.
- **A4** (refused diff posted as a suggestion): AGREE WITH CAUTION. Keep the refusal and the at-once block ([#1418](https://github.com/JN0V/workline/issues/1418)). Post the diff inert, fenced and capped, never auto-applied. The "live" evidence is mis-cited: [#2392](https://github.com/JN0V/workline/issues/2392)'s 1.4M tokens is a product-owner failure in the research table, not this rule. The prompt contradiction is real (`instruction.md:31-33` against `developer.go:668-669`); fix it regardless.
- **A5** (mode 644, text only): AGREE for a new text file of mode 100755 ([#1330](https://github.com/JN0V/workline/issues/1330) shows script projects are real). DISAGREE for binaries: neither the reviewer nor gitleaks can read them. Cited PR [#348](https://github.com/JN0V/workline/pull/348) is unrelated (App key).
- **A7** (`beyond.yaml` reason optional): AGREE, low gain. The reviewer's intent lens reads those reasons, so warn when one is missing.
- **A8** (merge fence, second round): AGREE WITH CAUTION on the second round, only with new input (the red output). DISAGREE on third-file edits until it is shown the reviewer re-reads a merge commit's non-conflict edits; otherwise unreviewed code rides in.
- **B1** (one note, 4,000 bytes): AGREE WITH CAUTION. Join the notes and cut at a line boundary. Do not go to the forge's limit: [#694](https://github.com/JN0V/workline/issues/694)'s Validation asks for a bound, and the note is copied into the pull request body and read by other roles.
- **B3** (closing words broken only before a reference): AGREE WITH CAUTION. The failure is silent and bad: a merge closes an unfinished issue. "Before an issue number" is not enough: forges also close on `fixes: #n`, `fixes issue #n`, `owner/repo#n`, URLs and, on GitLab, Jira keys and a configurable pattern. The gain is cosmetic.
- **B4** (DELETE `tryWords`): AGREE WITH CAUTION. It is a replacement, not a deletion. An agent that reports its try in prose and omits the field brings [#2572](https://github.com/JN0V/workline/issues/2572) back ("Not tried" beside a real try); `cmd:` agents will. Fall back to printing the closing words rather than asserting "no try".
- **B5** ("unread" heading, 3,000 cap): AGREE, negligible gain.
- **B6** (agent picks the commit type): AGREE WITH CAUTION, high risk. [#2198](https://github.com/JN0V/workline/issues/2198) was a real user's breaking change hidden from release notes by `chore`. Keep a floor: a shipped file changed means a type that bumps; the agent chooses only above it.
- **B7** (round subject): AGREE. Nothing parses it (grep: only `subject.go:181`).
- **B8** (objection form): DISAGREE as a developer-side change. The check exists because the tester's engine refused misnamed objections in 55 seconds, three times ([#913](https://github.com/JN0V/workline/issues/913)). Loosen the tester first, then this; otherwise [#913](https://github.com/JN0V/workline/issues/913) returns exactly. It is also not silent: it lands in the run's findings.
- **B9** (five whys never refuses): AGREE. `role.yaml`: "a round's answer refused keeps nothing"; a correct fix is discarded for a sixth why or 1,501 characters. Post what comes, warn.
- **C1** (nits shown as optional): AGREE WITH CAUTION. Each nit fixed enlarges the diff, re-triggers review and can add rounds toward the ceiling; C3 only protects frozen tests. Show them only in a round that already pushes code.
- **C2** (developer answers test findings): AGREE WITH CAUTION; the claimed gain is not real. The audit's own point 4 says the replay scores the diff, and the auditor did not check that any of the 4 cases was a round. `instruction.md:16-17` already tells the first run to write tests. [#1265](https://github.com/JN0V/workline/issues/1265)'s deadlock (3 findings, blocked at the cap) can return. Lighter: the developer may write a unit test; an acceptance-level one still goes to the tester. Measure as an arm before deleting 4 cases.
- **C4** (retry once before blocking): DISAGREE on a blind retry. Unlike `build-broken`, a retry at the same head has no new input; [#1120](https://github.com/JN0V/workline/issues/1120) is the owner asking not to re-run on the same input. The task already lets the agent say "cannot" in a note (`review.go:676`). Retry only when the answer has neither code nor note.
- **C8 / G** (prompt out of Go): AGREE WITH CAUTION. Round-only sentences must not become always-on in the cached system prompt, and some interpolate facts (`BeyondFile`, the Scope's name). No behaviour gain; about 20 cases churn.
- **D2** (`pending.txt` as a setting): AGREE. `proof.go:236` applies workline's own path to every project.
- **D5** (no code, 24 h): AGREE WITH CAUTION. `claim-hours` is already a setting, not set in stone. Go at once only on a stated reason with phase 2's `to` field; a silent no-code (crash, cap) keeps the wait, or [#1084](https://github.com/JN0V/workline/issues/1084) and [#1120](https://github.com/JN0V/workline/issues/1120) return.
- **F1** (left item per item): AGREE WITH CAUTION. Depends on unmerged phase 2. Asymmetric: a false `Closes` loses work, a false `Part of` costs a click. Default stays open.
- **G 26-29** ("never that test"): DISAGREE. The line already carries the exception ("unless the issue asks that behaviour to change"). Loosening invites the classic failure of editing a test to go green.
- **G 30-32** ("changes least"): DISAGREE for now. One held-out case, the auditor's own "unsure"; acting on it moves that case to the tune set.
- **`policy.md` DELETE**: DISAGREE on which copy. `internal/agent/prompt.go:130-131,206` puts it last in the user message "on purpose", after refusal feedback. Delete lines 39-43 of `instruction.md` instead.
- **B10** (drop "one line"): AGREE, trivial.

## KEEPs to question

- **C5/C6** are right, but the five-whys trigger `n >= 3` (`review.go:332`) is a hard-coded round number the audit files under B9 only.
- **A1**: keep, though A4's patch hand-over matters most here.

## Missed by the auditor

- `InertText` escapes every line opening on a code fence, `#`, `---` or `<` (`inert.go:20-24`): a note cannot hold a code block or command output. That hurts readability more than the broken "fix".
- `tries()` splits on blank-line paragraphs, so a try in a list item under another opener is lost.
- A round retitles the pull request when the computed type flips (`review.go:1015-1019`); it belongs to B6.
- `toTesterOnly` runs no agent and counts no round; C2 removes that saving.

## Safest, most gain

1. B9: never discard a fix for the form of the five whys.
2. D2 plus the A4 prompt contradiction: plain defects, no behaviour risk.
3. A4 hand-over of the refused diff, inert and capped, with A5 limited to executable text files.

## Riskiest

1. B6: agent-chosen commit type, silent release-notes loss ([#2198](https://github.com/JN0V/workline/issues/2198)).
2. B8 alone, and C2 without an arm: [#913](https://github.com/JN0V/workline/issues/913) and [#1265](https://github.com/JN0V/workline/issues/1265) return.
3. A2, with G 26-29 and B3 close behind: steering self-edit, tests edited to go green, issues closed by mistake.
