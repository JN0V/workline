# Product owner: a critique of the audit

An independent critique of [the product owner's audit](product-owner.md), part of [the hard-coded rules on each role, audited](README.md) (2026-12-08). Written by a run other than the audit's, which checked each recommendation against the code.

Verified on `d6ed7459e` by reading code and origin issues only; nothing replayed, pushed or commented. The role's prompt is at `roles/product-owner/prompts/instruction.md`, not the path the audit gives; the lines I checked (B3, B4, B8) match. No held-out points read.

**Per recommendation**

- **A1 DELETE `scenarios-unread`: DISAGREE as written.** The premise "the tester reads the Validation as written" is false.
  - `testsFirst` (`internal/engine/backlog.go:823-826`) sends an issue to tests only if `work.Scenarios` finds one.
  - The tester refuses otherwise with "no scenario to test" (`roles/tester/code/write.go:158-160`); the developer's bounds and the reviewer's intent read the same parser.
  - Deleting the hold alone brings back [#855](https://github.com/JN0V/workline/issues/855) and [#1019](https://github.com/JN0V/workline/issues/1019) exactly: prose goes to ready, tests are skipped without a word, and the fix can merge untested.
  - Safe only together with routing on a non-empty Validation and a tester that names scenarios from prose. Lighter: keep the hold only for a person's prose, with the role proposing the named scenarios (B3) instead of asking for a rewrite.
- **A2 LOOSEN headings: AGREE WITH CAUTION.**
  - Step 1 (a bold label read as a section) is safe and fixes [#2317](https://github.com/JN0V/workline/issues/2317), but it changes `work.Heading` for the tester and developer too.
  - Step 2 (a missing heading becomes `info`): DISAGREE for Scope and Validation. A ready issue without them has no developer bounds and no tests.
- **A3 DELETE `splitStance`: AGREE WITH CAUTION.** Code verified (`backlog.go:4116-4148`, English word lists). The replacement quote must still be an insider's, non-bot comment, as `markAsked` requires today. A quoted "don't split" then rests on the role, so make it propose, not act.
- **A4 LOOSEN `repeated` 40%: AGREE.** The failure it prevents ([#444](https://github.com/JN0V/workline/pull/444)) is only verbosity. Its drop ends in `nothing-to-refine` (`backlog.go:2575-2578`), which feeds the A8 block. Optional lighter form: keep it for near-verbatim copies only (about 90%).
- **A5 LOOSEN `asked-before`: DISAGREE.** An exact-text match is already the minimal form, and a reworded question passes. The audit shows no real firing and no gain. What returns is the same question re-asked each run, spending the person's attention. Lighter: keep the match, but return it to the role as feedback instead of a silent drop.
- **A6 LOOSEN `answer-unwritten`: DISAGREE.** Its only cited firing is void: [#2785](https://github.com/JN0V/workline/issues/2785) was closed on 2026-12-08 as "a harness fidelity defect, not an engine fault". The hold fires once and costs one read (`ledger.go:184-210`). It guards [#1331](https://github.com/JN0V/workline/issues/1331), where code shipped against a person's answer (scale 8x instead of 10x).
- **A7 LOOSEN `not-ready`: AGREE WITH CAUTION.**
  - The defect is real ([#2790](https://github.com/JN0V/workline/issues/2790) is open; `backlog.go:2590-2596`).
  - But "a ready after its own question means answered" lets a run woken by anything else turn silence into a yes. That is what [#2218](https://github.com/JN0V/workline/pull/2218) stopped, after three choices were built unasked.
  - Lighter: the `ready` quotes the answer, and the engine finds it again in a person's comment or body change since the ask. Keep the `askedNow` half (ask and ready in one run).
- **A8 DELETE the "drafted nothing" block: AGREE WITH CAUTION.**
  - The harm is real: [ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md) says the reason was wrong on 7 of 16.
  - "Rests until something changes" is the silent no-status state of [#951](https://github.com/JN0V/workline/issues/951) and [#1800](https://github.com/JN0V/workline/issues/1800).
  - Split the two cases. If nothing is lacking, there is no block. If a required section is lacking and nothing was drafted or asked, the issue waits on its reporter with the role's own note as the reason, not in Blocked.
  - Drop `RefineRetries`: two re-reads on the same text only spend tokens.
- **A9 LOOSEN the response, lift the cap of 5: AGREE WITH CAUTION.** The developer already filters unfound paths (`bounds.go:143`, `inRepo`), so writing the Scope whole is safe for the bounds. Mark the unfound line visibly, or an invented path misleads the people and roles who read the body. Lifting `maxSources` costs tokens until [#2759](https://github.com/JN0V/workline/pull/2759) merges.
- **B1 DELETE the light read: AGREE WITH CAUTION.**
  - "Can answer nothing but a label" is overstated: `note` is allowed (`role.yaml:25`, `kind.md`).
  - A full read of every issue without a kind is a token burst on an imported backlog. Until each is read, bug fixes wait for a person again ([#878](https://github.com/JN0V/workline/issues/878)).
  - [#2759](https://github.com/JN0V/workline/pull/2759) keeps the light read for runs with no issue due and for `cmd:` agents.
  - Lighter: let the light read flag "needs a full read".
- **B2 LOOSEN `close-reason`: AGREE WITH CAUTION.** Pin not-planned to propose in code, so a project's `close: act` setting can never carry it. For an outsider's issue, address the proposal to the project, not the reporter.
- **B3 LOOSEN a person's sections: AGREE WITH CAUTION.**
  - The prompt half ("ask only what the issue, comments or repository do not settle") is safe and is most of the gain.
  - The engine half still waits for a person's click, and a feature never times out. So the 2.3 of 10 is overstated; the gain is one click instead of a typed answer.
  - Keep `section-kept`: nothing of a person's is overwritten without the label.
- **B4 LOOSEN the threshold line: AGREE.** Keep "with its reason from the repository": [#2228](https://github.com/JN0V/workline/pull/2228) was added for a bound met by one byte ("below 830" met with 829).
- **B5 LOOSEN split: AGREE WITH CAUTION, defer.** No firing and no held-out case; confidence is low by the auditor's own word. Split on propose by default adds proposals to a person's attention. A3 alone fixes the known failure.
- **B6 DELETE dead caps: DISAGREE for now.** [#2759](https://github.com/JN0V/workline/pull/2759) says "another agent (`cmd:`, a fake) keeps today's path", so the eight-issue call and its caps still fire for any agent that does not read. Delete only if that path goes.
- **B7 LOOSEN comment cuts: DISAGREE, premise false.** A counted person's comments are already neither clipped nor dropped (`productowner.go:1608-1625`: `if !c.person { clipSaid }`, and "every comment of a person who counts" is kept). Only roles, bots and uncounted authors are cut, which is a sound guard. Nothing to do.
- **B8 prompt lines: AGREE.** One caution: "do not draft at all" may loosen only if "never invent" stays.

**KEEPs to question**

- **C11 `ready-looks-done` and `close-beside-refine`:** the engine picks which of the role's two contradicting acts wins. Returning the contradiction to the role is closer to a colleague. Low priority, no firing that hurt.
- **C4 `asks-spent` (3 rounds):** a fixed count; fine as a guardrail, but it should be a warning.
- All other KEEPs stand.

**Missed by the auditor**

- **`sources-same`** (`backlog.go:1920-1923`) refuses naming the same code twice. It is the direct cause of the "lacks code it had itself named" block on [#2377](https://github.com/JN0V/workline/issues/2377), and A8 does not remove it.
- **The feature label means never** (`assume.go:97-104`): the root of A7 is the guess by label, and only half of it is addressed.
- **`silentMax = 600`** (`backlog.go:1592`) clips the role's own note, the very text A8 wants posted as its word.
- **The `Draft:` and `IsDraft` holds in `NotReady`** (`backlog.go:3287-3292`): a string mark blocks ready, the same family as A1.
- **The roughly 25 silent rewrites** are counted in the summary, but only A9 and A10 are examined.

**Safest with most gain**

1. A8, in the split form above: the largest live effect on the Blocked column.
2. B4 with the prompt half of B3: prompt-only, reversible, the main class of misses.
3. A2 step 1 with A4: small, mechanical, and they remove feeders of the block.

**Riskiest**

1. A1 as written: untested fixes merge silently.
2. A7 as written: silence becomes a yes on a product choice.
3. A6: removes the guard of [#1331](https://github.com/JN0V/workline/issues/1331) on evidence that was a harness fault. B6 is next, as it breaks non-reading agents.
