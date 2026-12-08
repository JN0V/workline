# Product owner: the answer re-judged by a string test

Part 1 of 2 of the rules of [the product owner's audit](product-owner.md), read only at `origin/main` `d6ed7459e` on 2026-12-08. Next: [what the role may do, and what to keep](product-owner-acts.md).

## A. Rules that re-judge the role's answer by a string test

### A1. The Validation must hold the words Given / When / Then: `scenarios-unread`

- **Where**: `internal/backlog/scenarios.go:32-38`, hold at `internal/backlog/backlog.go:2612-2619`; the form's regexps `internal/work/scenarios.go:23-33`; prompt `instruction.md:82-85`.
- **What**: a `ready` is refused when the parser finds no scenario in the Validation. The issue stays in refine and a person is told to rewrite it "as `- **Name:** Given …, When …, Then …`".
- **Fires**: DomoticsCore [#195](https://github.com/JN0V/DomoticsCore/issues/195), a person's Validation: "The maintainer opens a doc-only pull request and sees it mergeable without the builds; then a code pull request, and sees the builds run." Held: "its Validation names no scenario the tester reads". Also found on workline [#79](https://github.com/JN0V/workline/issues/79), [#83](https://github.com/JN0V/workline/issues/83), [#85](https://github.com/JN0V/workline/issues/85) (6 issues by search). Conformance: `ready-prose-validation-held`.
- **Why added**: [#855](https://github.com/JN0V/workline/issues/855), [#1019](https://github.com/JN0V/workline/issues/1019)/#1025 (2026-11-04): a prose Validation reached ready and skipped its tests "without a word".
- **Human test**: no. A tester reads that sentence and writes two tests; nobody sends a clear acceptance criterion back for its grammar.
- **Recommendation**: **DELETE** the hold. The tester reads the Validation as written; its "no test possible" path already exists. Keep Given/When/Then as the form the role writes.
- **Held-out**: none directly. dc-191's point asks for "Given/When/Then scenarios": the point carries the same rule and is a candidate to loosen.
- **Confidence**: high.

### A2. Sections exist only under `## Need`, `## Validation`, `## Scope`: `not-ready: X is missing`

- **Where**: `internal/work/work.go:186-194` (only `## ` and `### `), `internal/work/headings.go:44-51` (one exact heading per meaning), `internal/backlog/backlog.go:3277-3296` (`NotReady`), `:1580-1589`, `:2600-2606`.
- **What**: a body that states its need, acceptance and scope in any other shape "lacks" them. `ready` is refused, and the role adds the sections a second time.
- **Fires**: workline [#2317](https://github.com/JN0V/workline/issues/2317), sections written as bold labels (`**Need:** …`). The line said "left it lacking Need"; the role added a second `## Validation` and `## Scope`. Held-out `wl-2317` `[sections-once]` asks exactly that this not happen.
- **Why added**: the first engine (2026-10), to tell "refined" mechanically; ADR-0039.
- **Human test**: no. A person reads "**Need:**" as the need.
- **Recommendation**: **LOOSEN**. First step, no new marker: `Heading` also reads a bold label on its own line as that section, so the role rewrites in place. Second step: a missing heading at `ready` becomes an `info` finding, not a refusal.
- **Held-out**: `wl-2317` `[sections-once]`, half a case (0.33 of 10).
- **Confidence**: high on the defect; medium on the fix's reach, since the tester and developer read sections through the same table.

### A3. "Did a person ask a split?" read by a regexp on the word "split"

- **Where**: `internal/backlog/backlog.go:4116-4148` (`splitStance`, with `splitNegation` and `splitDoubt`), `:4154-4172` (`markAsked`), used at `:1193-1200`.
- **What**: `split` is off by default. The role's `split` is done only if the regexp finds, in a person's comment, the English word "split" with no negation or doubt word before it in its clause.
- **Fires**: by construction, on any ask that avoids the word: "break this in two", "découpe-la en deux". No real firing found; how often is unknown.
- **Why added**: [#1726](https://github.com/JN0V/workline/pull/1726) (2026-11-17): the role did not split when a person asked.
- **Human test**: no. A keyword list decides what a person meant, in one language.
- **Recommendation**: **DELETE**. The role already quotes evidence for a `close` (`{issue, text}`, found again by the engine); a `split` that quotes a project member's comment is on for that issue. The quote being there is a fact; what it means is the role's call.
- **Confidence**: high.

### A4. A draft dropped when 40% of its words are "said above": `repeated`

- **Where**: `internal/backlog/repeat.go:19` (`RepeatedPercentMax = 40`), `:23-33` (the common-word list), `internal/backlog/backlog.go:2677-2730`; setting `role.yaml:91`; prompt `instruction.md:161-166`.
- **What**: a Need draft, an example or a bug's steps is left out past 40% overlap with the text above. If nothing else was drafted, the whole act is dropped as `nothing-to-refine`.
- **Fires**: conformance `each-thing-said-once`, `repeated-percent-max-is-a-setting`, `description-rewritten-plain`. A good example reuses the need's nouns by nature; a bag of words cannot tell a restatement from a concrete case.
- **Why added**: [#444](https://github.com/JN0V/workline/pull/444) (2026-10-26), ADR-0039 amended.
- **Human test**: a colleague says "this repeats the top, cut it" by reading, never by counting.
- **Recommendation**: **LOOSEN** to the prompt line that already exists. Delete the measure and the setting.
- **Confidence**: medium-high.

### A5. A question never asked twice, matched by its exact text: `asked-before`

- **Where**: `internal/backlog/backlog.go:3400-3421`, `:3427-3445`, `:3462-3504`.
- **What**: each question is cut out by regexps on "?", lowercased and compared with earlier ones. An identical one is removed; if none is left the ask is dropped.
- **Fires**: conformance `same-question-not-asked-twice`: "not asked again, though its reporter answered since". If the answer missed the point, the role cannot re-ask in the same words, while a reworded one passes.
- **Why added**: [#137](https://github.com/JN0V/workline/pull/137) (2026-10-05).
- **Human test**: a person does re-ask when the answer missed it.
- **Recommendation**: **LOOSEN** to the prompt line (`instruction.md:394-396`). Keep `already-asked` (no second message before an answer).
- **Confidence**: medium.

### A6. A `ready` held because the engine thinks a comment was not written into the spec: `answer-unwritten`

- **Where**: `internal/backlog/ledger.go:184-210`; the follow-up task sentence `roles/product-owner/code/productowner.go:1321-1326`.
- **What**: a person commented, the role read it and proposes `ready` with no `refine` that wrote something. The `ready` is refused once, for one more read.
- **Fires**: workline [#2551](https://github.com/JN0V/workline/issues/2551): after the owner's answer the role "read it 10 times (about 13k tokens each) and drafted nothing". The owner ruled on 12-07 that a run refused only by this guard counts as carried on ("an engine fault, [#2785](https://github.com/JN0V/workline/issues/2785)"). Conformance: `ready-held-for-an-unwritten-answer`, `ready-held-when-its-refine-writes-nothing`, `ready-taken-after-its-hold`.
- **Why added**: [#1331](https://github.com/JN0V/workline/issues/1331), [#1363](https://github.com/JN0V/workline/pull/1363) (2026-11-11): answers given in comments never reached the body the tester builds from.
- **Human test**: a colleague asks once "did you fold his answer in?"; they do not refuse the hand-over when the answer is "it already says so".
- **Recommendation**: **LOOSEN** to the prompt line (`instruction.md:405-411`) and an `info` finding. **Unsure**: the owner took this change out of [#2791](https://github.com/JN0V/workline/pull/2791) himself, because the replay harness caused the held-out firing ([#2792](https://github.com/JN0V/workline/pull/2792)). Ask him before touching it.
- **Confidence**: medium.

### A7. A `ready` refused while "its question waits", though the role judged it answered: `not-ready`

- **Where**: `internal/backlog/backlog.go:2590-2596`; `internal/backlog/assume.go:97-104` (a feature's question never times out).
- **What**: on a feature (by label) or at cautious, any open question of the role blocks its own later `ready`, unless the engine sees a comment or a body change at the right moment.
- **Fires**: workline [#2444](https://github.com/JN0V/workline/issues/2444): the reporter answered by editing the body, the role read it, and a later `ready` got "question waits for a person's answer". Held-out `wl-2444` `[answer-taken]`: 0.14 baseline, 0 of 3 in the arm. Issue [#2790](https://github.com/JN0V/workline/issues/2790) is open. Conformance: `feature-ready-held-by-an-earlier-question`, `feature-asked-at-enterprising-not-ready`.
- **Why added**: [#2218](https://github.com/JN0V/workline/pull/2218) (2026-11-26): "a product choice is never settled by timeout".
- **Human test**, in three parts:
  - Silence is not a yes on a product choice: a human rule and the owner's. Keep.
  - The engine deciding whether the answer came: no. The role asked; it reads the answer wherever the person wrote it.
  - Every question on a feature is a product choice: a guess by label. "Which file holds it?" waits for ever too.
- **Recommendation**: **LOOSEN**. Keep "no `assume` on a product choice"; the prompt already says which questions are choices (`instruction.md:217-223`). A `ready` the role gives after its own question means "answered": taken, its reason posted. [#2790](https://github.com/JN0V/workline/issues/2790)'s fix patches one path of the same guess.
- **Held-out**: `wl-2444`, one case (0.67 of 10).
- **Confidence**: medium-high.

### A8. A read that writes nothing blocks the issue: "drafted nothing", "left it lacking", `needs-spent`

- **Where**: `internal/line/states.go:460-469`; `internal/line/unrefined.go:23` (`RefineRetries = 2`), `:162-172`; `internal/line/outcome.go:198-201`; the reason built at `internal/backlog/backlog.go:1597-1615`.
- **What**: the role read an issue and proposed nothing: woken twice more, then Blocked "for a person" with the engine's reason. Code named twice: Blocked, "said again it lacks code".
- **Fires**: "drafted nothing" is on 27 issues by search ([#2376](https://github.com/JN0V/workline/issues/2376), [#2342](https://github.com/JN0V/workline/issues/2342), [#2152](https://github.com/JN0V/workline/issues/2152), [#2398](https://github.com/JN0V/workline/issues/2398) …). The research page says it was wrong on 7 of 16, and 57 of 149 open issues were Blocked on 12-02. workline [#2377](https://github.com/JN0V/workline/issues/2377) was blocked for lacking code it had itself named. Held-out `wl-2377`: 0.14 baseline, 0 of 3 in the arm (cause in the arm not looked into).
- **Why added**: [#951](https://github.com/JN0V/workline/issues/951)/#956 (11-03), [#980](https://github.com/JN0V/workline/issues/980), [#1800](https://github.com/JN0V/workline/issues/1800): issues left silently unrefined.
- **Human test**: a product owner who finds nothing to add says so and moves on. Nobody files that as a blocker.
- **Recommendation**: **DELETE** the block. The role's `note` is posted as its word; the issue rests until its text, a comment or a label changes. An answer that does not read is an engine error (retried, said), not a judgement.
- **Confidence**: high on the harm; medium on the replacement, which must keep ADR-0063's property (every open issue due, waiting on someone named, or done).

### A9. The Scope's lines are edited by the engine: `scope-line-dropped`, `scope-without-files`, `sources-unknown`

- **Where**: `internal/backlog/backlog.go:2390-2463`; `internal/work/scope.go:57-72`; `:22-26` (`Guessed:`, `New:` marks); `maxSources = 5` at `backlog.go:899`.
- **What**: each path the Scope names must be a tracked file, a matching glob, or on a `New:` line. Otherwise that line is cut; if nothing checkable is left the whole Scope is dropped. Sources are capped at 5.
- **Fires**: conformance `scope-paths-found-or-marked-new`, `scope-keeps-a-build-output`, `scope-files-taken-from-its-text`.
- **Why added**: ADR-0065 change 2 (the Scope's paths are the developer's write bounds); [#970](https://github.com/JN0V/workline/issues/970), [#1355](https://github.com/JN0V/workline/issues/1355), [#1411](https://github.com/JN0V/workline/issues/1411).
- **Human test**: mixed. A path that does not exist is a provable fact and the bounds are a guard; silently rewriting a colleague's text is not what a colleague does.
- **Recommendation**: **KEEP** the existence check. **LOOSEN** the response: write the Scope whole and say the unfound path on the issue for the role's next read. Lift the cap of 5.
- **Confidence**: medium.

### A10. Engine-written links and "closed" marks in the role's text

- **Where**: `internal/backlog/backlog.go:2735-2762`, `internal/backlog/write.go:73-200`.
- **What**: a bare `ADR-0026` becomes a link; a cited closed issue is marked closed.
- **Recommendation**: **KEEP** (an editor's touch on converging facts). Confidence high.
