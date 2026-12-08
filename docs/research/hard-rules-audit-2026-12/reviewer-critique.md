# Reviewer: a critique of the audit

An independent critique of [the reviewer's audit](reviewer.md), part of [the hard-coded rules on each role, audited](README.md) (2026-12-08). Written by a run other than the audit's, which checked each recommendation against the code.

Critique of the reviewer audit (code read at `d6ed7459e`; "(PR)" = `62667dcad`). Cited lines check out unless said; nothing was replayed or measured.

**Per recommendation**

- **R1 LOOSEN — AGREE WITH CAUTION.** Confirmed: `codeFiles` drops ignored paths (`reviewer.go:585-605`) and the PR's diff uses that pathspec. Name the ignored files changed rather than inline their diff: a large docs or CHANGELOG diff would push code past the 1500-line cut, and the reader would start duplicating the documentalist.
- **R4 LOOSEN — AGREE WITH CAUTION.** Confirmed: `rulesHold` returns before any agent (`reviewer.go:349`, `427-431`); `internal-code` has no level, so it blocks. Default it to warn first. Deleting `rulesHold` while the rule still blocks pays one whole-repository read on a head that must change, then a second. [#1777](https://github.com/JN0V/workline/issues/1777) was fixed by rewording the templates ([#1778](https://github.com/JN0V/workline/pull/1778)), so any user citing `ADR-12` or `RFC-7` in a comment still hits it.
- **R5 DELETE — AGREE WITH CAUTION.** `long-comment` is already `Level: "warn"` (`rules.go:131-135`), so it never withheld a review. The [#2685](https://github.com/JN0V/workline/pull/2685) example shows lenses missing dotfiles, not this rule doing harm. Gain is noise only; a prompt line would keep the house convention.
- **R6 DELETE — AGREE.** It already only warns since [#1257](https://github.com/JN0V/workline/issues/1257), and on the PR nothing judges the guess. The reader reads comments anyway.
- **R7 DELETE — AGREE WITH CAUTION.** Cut confirmed (`intent.go:291-314`); the `wl-2725` charge is at `reference.yaml:602`. Keep a far cap. The auditor missed that `testimony` only shows commit bodies of `st.From..`; earlier ones appear as "Reviewed before, not shown here", so lifting the cap alone does not show the whole author's text.
- **R8 LOOSEN — AGREE WITH CAUTION.** Confirmed (`intent.go:93-113`); no logged misfire, so the gain is unproven. The issue body is not filtered by who wrote it, unlike comments, and the PR prompt lets an issue hold a merge: more text shown means more unvetted text with that power.
- **R9 LOOSEN — split.**
  - Read lines from the raw answer: AGREE. It needs no second call, fixes [#2793](https://github.com/JN0V/workline/issues/2793) and the 3 lost runs. Caution: the parser strips `>` and `-`, so a quoted or example `BLOCK` line counts as a block.
  - Drop the mandatory phrase: DISAGREE. `verify.go:152` (PR) requires it only when there is no KEEP/DROP/BLOCK/WARN line at all. Warnings alone already pass, so the auditor's "add" case exists. Dropping it turns a refusal, an apology or a truncated answer into a clean review.
  - Ask once more: AGREE WITH CAUTION. Only when nothing reads, and as a cheap "restate your answer", not a second whole read.
- **R12 LOOSEN — AGREE WITH CAUTION (risky).** Confirmed (`intent.go:246-248`: bots, own, engine notes skipped). The PR prompt says a person's waiver "holds nothing" and the latest ask "weighs most". A developer role's comment shown unmarked lets the author waive its own block; the reviewer's own past comment anchors it. Show only the tester's answer, labelled as a role and never as a person.
- **R13 DELETE later — AGREE WITH CAUTION.** Only after R12 lands and is measured. Otherwise [#1303](https://github.com/JN0V/workline/issues/1303) returns: the reader re-raises a missing test at every head, never seeing "none needed". On the PR `weighing` and `askWeighs` are still called (`reviewer.go:395-400`), so it is not dead yet.
- **R16 DELETE — DISAGREE for now.** `beyondListed` reads all messages `base..head`; `testimony` does not (see R7). After a second push, a round commit's "Beyond the Scope" list would vanish. Safe only once testimony covers the whole range.
- **R19a LOOSEN — AGREE that it is measure-only.** Change nothing before a measure; the line was added because clean changes were held.
- **R19 "last line" DELETE — DISAGREE** (same as R9). **`KEEP`/`DROP` DELETE — AGREE:** the PR writes an empty `candidates{}`, so no first review is ever shown.
- **R19b (owner) —** restore the question to a person before the outside issue; that is the human-like half.
- **S1 LOOSEN — AGREE WITH CAUTION.** No held-out spec case exists, so it cannot be measured today. Write cases first; a whole-repository reader on 5 specs a run costs far more than 4 small lens calls.
- **S2 LOOSEN — AGREE WITH CAUTION.** Confirmed (`spec.go:379-396`). Exempt "what the spec lacks" findings only; keep the quote check for the rest while Importants hold `ready`.
- **S3 DELETE with S1 — AGREE WITH CAUTION.** Without a judge, one false Important holds `ready` and costs a product-owner round. Keep it until S1 is measured.
- **S4 DELETE — AGREE.** Confirmed (`spec.go:229-237`). It is independent of S1 and safe while S3's judge stays.
- **S5 DELETE — DISAGREE without the replacement first.** It is the fix for [#1356](https://github.com/JN0V/workline/issues/1356), where an answered finding was held again; deleting it brings back holds up to round 5, then a person. Showing prior findings and the old body is the right design, but must work on `forge: local` (the record keeps `sp.Before`, usable).
- **S6 `spec-lines-max` LOOSEN — AGREE. Picker DELETE with S1 — AGREE, same caution as S1.**
- **S8 LOOSEN — AGREE.** Prompt only, no code checks it; negligible either way.

**KEEPs to challenge, and what was missed**

- **R2 KEEP — should be LOOSEN.** The default `ignore` (`role.yaml:78`) holds `**/*.md` and `**/*.txt`. A user's change to `CMakeLists.txt`, `requirements.txt`, `AGENTS.md` or prompt files alone "asks nobody" and passes. workline's own config narrows it because its prompts are code; users get no such protection.
- **R15 KEEP — weaker than stated.** On the PR, 1500 lines are shown and the rest is "in the files", with no file list. For an agent without file access the rest is silently unread, yet the head is recorded as reviewed. List every changed file, or say "not reviewed whole".
- **R10 —** the `ai-findings` switch still names eight dead lenses (`reviewer.go:2502`, PR): a config trap.
- **Gains —** "+0.3" and "+0.5 to +1 of 10" are inferred, and the cited held-out cases move to the tune set, so they cannot prove their own fix.

**Safest with most gain**

1. R9, raw-answer parsing only (keep the phrase).
2. R7, with a far cap and the whole commit range shown.
3. R6 delete, together with R4 defaulted to warn.

**Riskiest**

1. Dropping the `no blocking defect` requirement (R9/R19): silent passes.
2. R12 unfiltered, and R13 before it: self-waivers, or [#1303](https://github.com/JN0V/workline/issues/1303) back.
3. S5 or S3 deleted before a measured S1: `ready` held in loops.
