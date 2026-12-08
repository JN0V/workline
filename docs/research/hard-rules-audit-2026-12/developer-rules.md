# Developer: the inventory of hard-coded rules

The rules of [the developer's audit](developer.md), one by one, read only at `origin/main` `d6ed7459e` on 2026-12-08. Paths are relative to the repository; `dev/` stands for `roles/developer/code/`.

## A. Bounds: which files it may write

**A1. Gate and CI files refused** — `dev/bounds.go:204`, `:370` (`gate-file`).
- What: a patch to `.workline/`, `.github/workflows`, `.github/actions`, `.gitlab-ci.yml`, `.gitlab/ci` or a file a gate's check runs is refused; the rest is kept.
- Example: `developer/refuses-gate-file`, `scope-person-only-path-part-of`.
- Why: [#680](https://github.com/JN0V/workline/pull/680), ADR-0054 step 2, principle 6.
- Human test: a contributor does not self-approve CI changes.
- **KEEP** (safety). See A4 for what to loosen around it.

**A2. Steering files refused** — `dev/bounds.go:374`, `internal/steer/steer.go:20`.
- What: what CODEOWNERS lists; with no CODEOWNERS, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `copilot-instructions.md` and every page they link, a linked folder whole.
- Example: `developer/refuses-steering-file`, `pr-bounds-codeowners-is-the-list`. workline's CODEOWNERS lists 24 entries.
- Why: [#680](https://github.com/JN0V/workline/pull/680), ADR-0068 §4.
- Human test: yes for what CODEOWNERS lists. Without it, "every linked page" is a guess that blocks (against principle 15): a project whose `AGENTS.md` links `docs/` loses all its docs to the developer.
- **KEEP** with CODEOWNERS. **LOOSEN** without: agent files only; linked pages become "beyond the Scope, listed". Confidence medium: no real firing found.

**A3. Frozen acceptance tests read-only** — `dev/bounds.go:376` (`acceptance-test-edit`).
- Example: `developer/refuses-acceptance-test-edit`, `worktree-reverts-frozen-test`.
- Why: [#680](https://github.com/JN0V/workline/pull/680), ADR-0055 (red first).
- Human test: a colleague rejects a developer who edits the acceptance test to pass.
- **KEEP**.

**A4. Refused work is thrown away** — `dev/bounds.go:632-660`, `dev/pullrequest.go:476`, `dev/developer.go:877`.
- What: a refused file keeps only its name and rule; the diff is dropped. The pull request says `Part of`, or, when the only change was refused, the issue is blocked for a person at once.
- Example: `developer/refused-at-apply-sent-to-a-person`, `left-for-a-person-said-on-top`. Live: [#2392](https://github.com/JN0V/workline/issues/2392), "blocked on person-only files, with 1.4M fresh tokens spent" (`docs/research/course-to-v1-2026-12/10-why-roles-judge-badly.md`).
- Why: [#1418](https://github.com/JN0V/workline/issues/1418), [#2158](https://github.com/JN0V/workline/pull/2158).
- Human test: a human who may not push a workflow change attaches the patch for the maintainer.
- **LOOSEN**: keep the refusal, post the refused diff as a suggestion the person applies. Confidence high on the gain, medium on the mechanics.
- Contradiction to fix either way: `instruction.md:31-33` says "you write all the same: refused"; the task (`dev/developer.go:668-669`) says "Never, whatever the change needs … such a change is reverted".

**A5. Only text files, mode 644** — `dev/worktree.go:69`, `:104` (`core.fileMode=false`), `internal/engine/engine.go:3835` (`notText`).
- What: a binary, link or submodule is refused. The executable bit is never read; a patch making a file of another mode than 100644 is refused.
- Example: `developer/worktree-refuses-symlink-out`, `engine/patch-a-mode-change-refused`, `developer/edits-an-executable-file`.
- Why: [#709](https://github.com/JN0V/workline/pull/709) ("a role writes text files"), [#348](https://github.com/JN0V/workline/pull/348), [#1330](https://github.com/JN0V/workline/issues/1330).
- Human test: a human adds an executable `scripts/x.sh`, or a PNG fixture a test needs. Here the script lands non-executable, silently, and the fixture is "left for a person".
- **KEEP** links out and submodules (safety). **LOOSEN** the rest. Confidence medium: no real firing found.

**A6. A patch whose files cannot be told apart is refused** — `dev/bounds.go:647`. **KEEP** (principle 12).

**A7. Files beyond the Scope listed, with a reason in `.workline/beyond.yaml`** — `dev/bounds.go:386`, `dev/words.go:32`, task `dev/developer.go:664-666`.
- Why: ADR-0065 change 2 (it was a hard fence before, [#921](https://github.com/JN0V/workline/issues/921)).
- **KEEP** the listing (a fact). **LOOSEN** the file: a missing reason is no fault. Low priority.

**A8. Merge round: only the conflicted files, one try** — `dev/conflict.go:344`, `:383`, `:338`, `:452`.
- Example: `developer/merge-round-markers-left-stops`.
- Why: [#1368](https://github.com/JN0V/workline/pull/1368), ADR-0067.
- Human test: a real merge often needs a line in a third file (a caller of a renamed function). A human fixes it in the merge commit, and retries when red.
- **KEEP** the marker check and "nothing red pushed". **LOOSEN** the fence to "said, listed", and allow a second round. Confidence medium.

**A9. The bounds check on the pull request, no agent** — `dev/prbounds.go`. **KEEP**.

## B. What it may say, and how

**B1. One note, own issue, 4,000 bytes** — `dev/bounds.go:42`, `:690-707`.
- What: a second note is dropped, a longer one cut mid-text.
- Example: `developer/note-on-its-own-issue`. Why: [#786](https://github.com/JN0V/workline/pull/786) ([#694](https://github.com/JN0V/workline/issues/694)).
- **LOOSEN**: notes joined into the one comment; cap at the forge's limit. Confidence high, gain small.

**B2. Any other comment, label, merge or close refused** — `dev/bounds.go:669-671`, `:710`.
- Example: `developer/has-no-merge-intention`.
- **KEEP** (ADR-0054, safety).

**B3. Closing keywords broken in every note** — `internal/kit/devmark/inert.go:10`, `:18`.
- What: every `fix`, `fixes`, `fixed`, `close`, `closing`, `resolve`, `implement…` gets a zero-width space, with or without an issue number after it.
- Example: `developer/not-done-closing-words-inert`. Why: [#786](https://github.com/JN0V/workline/pull/786).
- Human test: escaping headings and `@` is a fair safety net. Breaking "fix" in "I fixed the parser" corrupts search and copy for nothing.
- **LOOSEN**: break the keyword only before an issue reference. Confidence high.

**B4. Tries read by an opening keyword** — `dev/pullrequest.go:344` (`tryWords`), `:330`, `:337`.
- What: a paragraph is a try only when it opens on `Tried`, `Ran`, `Run` or `Tested by hand`. Otherwise the description says "Not tried: the commands the issue names to verify it, nor a person's use of it".
- Example: `developer/round-rewrites-its-description`. Why: [#2666](https://github.com/JN0V/workline/pull/2666) ([#2572](https://github.com/JN0V/workline/issues/2572)), ADR-0043.
- Human test: the same family as the tester's keywords. Not removed by phase 2.
- **DELETE** the regexp: a `tried` list in the agent's file, printed as written; with none, the fact "its agent lists no try". Confidence high.

**B5. Closing words must be `[]` or YAML** — `internal/agent/closing.go:23`, task `dev/developer.go:630`, `dev/words.go:38` (3,000 bytes).
- Example: `developer/claude-prose-answer-keeps-code`. Why: [#749](https://github.com/JN0V/workline/pull/749) ([#746](https://github.com/JN0V/workline/issues/746)).
- **KEEP** the parse (already tolerant). **LOOSEN** the heading "unread" and the cap.

**B6. The summary line, and a computed commit type** — `dev/pullrequest.go:65-88`, `dev/subject.go:31-66`, `:105-135`, task `dev/developer.go:628-630`.
- What: one line, a length limit, lower-case first, no closing dot; a subject failing the committer's check is replaced by the issue's title, then "the code of #n". The type is computed: `fix` for a bug, `feat` otherwise, `chore` or `fix` for a task by a "shipped file" word list.
- Example: `developer/agent-subject-too-long-not-cut`, `task-on-shipped-code-typed-fix`. Why: [#2222](https://github.com/JN0V/workline/pull/2222), [#2201](https://github.com/JN0V/workline/pull/2201) ([#2198](https://github.com/JN0V/workline/issues/2198)).
- Human test: the length is the project's commit rule. The type is judgement: a human picks `refactor`, `docs`, `perf`.
- **KEEP** the check and fallback. **LOOSEN** the type: the agent's own when the committer allows it. Confidence medium: release tools read the type ([#2198](https://github.com/JN0V/workline/issues/2198)).

**B7. Round commit subject fixed** — `dev/subject.go:180`. **LOOSEN**, low priority.

**B8. Objection form** — `dev/bounds.go:672-683`, `:596-628`, task `dev/developer.go:685-692`.
- What: posted only with a line, a scenario, a kind and a why; the scenario must spell one of the issue's or be a declared test id; else "not posted".
- Example: `developer/objection-names-no-scenario-held`. Why: [#915](https://github.com/JN0V/workline/pull/915) ([#913](https://github.com/JN0V/workline/issues/913)), [#1292](https://github.com/JN0V/workline/pull/1292).
- Human test: "this test is wrong, line 40, because…" is heard even with the scenario misnamed.
- **LOOSEN**: test, line and why are enough; the tester's agent reads the why (the owner's ruling on wl-2714). Needs the tester's side. Confidence medium-high.

**B9. Five whys: the form refuses the answer** — `dev/review.go:332`, `:880-888`, `internal/whys/whys.go:21`, `:55-107`.
- What: from round 3, on a finding seen before: exactly one note opening on `Five whys`, at most 1,500 characters, whys numbered in order, at most five, `Problem:`, `Root cause:`, `Action (<kind>):` with kind in `issue|test|doc|code|decision`. Otherwise the whole answer, fix included, is refused.
- Example: `developer/round-three-five-whys`, `round-three-edited-then-failed-refused`. Why: [#671](https://github.com/JN0V/workline/pull/671), [#686](https://github.com/JN0V/workline/pull/686).
- Human test: a retrospective is good practice; discarding a correct fix for a sixth why is not.
- **LOOSEN**: ask, post what comes, warn, never refuse the fix. Confidence high.

**B10. "A note a finding, one line"** — `dev/review.go:709`. Guidance only. **KEEP**, drop "one line".

## C. The review round

**C1. Only blocking and Important findings are asked** — `internal/kit/devmark/review.go:135-141`, task `dev/review.go:701`.
- What: nits are counted and the agent is told "not asked, leave them"; other warnings are not shown at all.
- Example: `developer/skips-nits`, `skips-a-simplicity-nit`. Why: [#686](https://github.com/JN0V/workline/pull/686), ADR-0051, ADR-0068 step 4.
- Human test: a human reads the whole review and fixes cheap nits in the same push. No round for nits alone is right.
- **LOOSEN**: when a round runs anyway, show them as optional. Confidence medium.

**C2. Test findings go to the tester; "Write no test for them"** — `dev/testfindings.go:34`, `:78`, `:177`, task `dev/review.go:695`.
- What: a `tests`-lens finding on a line of code is taken out of the round and posted on the tester's Draft as kind `missing`. If the tester says "none needed" and the reviewer still blocks, the issue is blocked for a person.
- Example: `developer/round-sends-a-test-finding-to-the-tester`, `round-blocks-on-a-test-finding-held-needless`. Why: [#1300](https://github.com/JN0V/workline/pull/1300) ([#1265](https://github.com/JN0V/workline/issues/1265)).
- Human test: a developer told "this branch has no test" writes the unit test; acceptance tests are the tester's. Routing by lens name is a keyword route.
- Held-out: 4 of 11 cases carry an "is there a test" point (wl-2620, wl-2626, wl-2531, wl-2722). Unsure: I did not check whether wl-2620's round held a tests-lens row.
- **LOOSEN**: the developer's agent gets the finding and decides. Confidence medium: it undoes a deliberate split, so measure it as an arm.

**C3. A fix turning a frozen test red on a green head is not pushed** — `dev/review.go:977`. Why: [#992](https://github.com/JN0V/workline/pull/992) ([#987](https://github.com/JN0V/workline/issues/987)). **KEEP**.

**C4. One try, then blocked for a person** — `dev/review.go:1041`, `:1050`, `:1055`, `dev/conflict.go:452`.
- Example: `developer/round-holding-a-check-wrong-blocks`, `round-undoing-green-blocks`, `round-objecting-again-on-a-finding-blocks`. Why: [#938](https://github.com/JN0V/workline/issues/938), [#987](https://github.com/JN0V/workline/issues/987).
- Human test: right when the developer says "I cannot"; wrong for a failed attempt. The engine cannot tell the two; the agent can.
- **LOOSEN**: a `cannot: why` field; with none, asked once more, as `build-broken` is. Confidence medium.

**C5. Round ceilings: 5 disputes or 10 rounds** — `dev/review.go:317`, `:1339`, `role.yaml:109`. Live: [#2721](https://github.com/JN0V/workline/pull/2721). **KEEP** as a guardrail.

**C6. Same failure twice stops** — `dev/review.go:1371`. **KEEP**.

**C7. An unreached round is not counted** — `dev/review.go:869`. **KEEP**.

**C8. Judgement sentences in the round's task** — `dev/review.go:679`, `:704-709`.
- Why: [#922](https://github.com/JN0V/workline/pull/922), [#992](https://github.com/JN0V/workline/pull/992), [#2248](https://github.com/JN0V/workline/issues/2248). Good advice, but it is prompt written in Go, what wl-2690 was sent back for.
- **LOOSEN** by moving it to `roles/developer/prompts/`.

## D. Proof, Draft or ready, caps

- **D1. Ready only when green, no cap, agent not failed** — `dev/pullrequest.go:126`. **KEEP**.
- **D2. The proof** — `dev/proof.go:71-180`. **KEEP**. Defect: `dev/proof.go:236` hard-codes workline's own `tests/conformance/pending.txt`; it should be a setting.
- **D3. Does not build: asked again once** — `dev/developer.go:901-920` ([#1083](https://github.com/JN0V/workline/issues/1083)). **KEEP**; the model for C4.
- **D4. Caps** — `role.yaml:74-82`, `dev/proof.go:398`. **KEEP** as guardrails.
- **D5. No code: claim kept 24 h, then blocked** — `dev/developer.go:885-888`, `dev/said.go:79`, `internal/line/claimwait.go`. Why: [#1084](https://github.com/JN0V/workline/issues/1084), [#1120](https://github.com/JN0V/workline/issues/1120). A human says why the same day. **LOOSEN**: a stated reason goes to its owner at once. Confidence medium.
- **D6. Per-issue token backstop** — `internal/line/backstop.go:35`. **KEEP**.

## E. The pick

Tests first, Scope overlap, assigned or claimed issues — `dev/developer.go:362-374`. **KEEP**: order and ownership.

## F. The pull request's text

- **F1.** After phase 2, every `left.yaml` item makes the pull request `Part of`. **LOOSEN**: per item, or `Part of` stays the majority (43 of 63 on [#2645](https://github.com/JN0V/workline/issues/2645), the owner's figure, not recounted).
- **F2.** Tests in a commit apart — `dev/pullrequest.go:115`. **KEEP**.

## G. Prompt lines

`roles/developer/prompts/instruction.md`; the checklist came with [#2304](https://github.com/JN0V/workline/pull/2304) and was never measured held out.

| Lines | Text | Verdict |
|---|---|---|
| 12-25 | each Validation sentence has its code and test; search every use, docs, changelog | KEEP: `[no-doc-left-wrong]`, `[docs-say-who]` hinge on it |
| 26-29 | "An existing test turned red is your regression: fix your code, never that test" | LOOSEN: a stale test is changed and said |
| 30-32 | "take what changes least for whoever uses the code today" | LOOSEN, unsure: biases to the smallest diff (`[reads-shared]`, one case) |
| 39-41 | "A fix the issue does not ask … is said, not made" | KEEP in spirit; soften the absolute |
| 42-43 | never edit an acceptance test; never merge, label, close | KEEP |
| `policy.md` | repeats `instruction.md:39-43` word for word | DELETE the duplicate |

Task text in Go (`dev/developer.go:627-725`, `dev/review.go:630-715`, `dev/conflict.go:321-341`): about 110 lines. Facts stay in Go; judgement moves to the prompt files.

## H. Merge policy

About 30 `developer/merge-normal-holds-*` cases hold the developer's output by fixed tests, but they are the person's written classes (principle 1, ADR-0042). **KEEP**; not read rule by rule.
