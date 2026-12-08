# Product owner: what the role may do, and what to keep

Part 2 of 2 of the rules of [the product owner's audit](product-owner.md), read only at `origin/main` `d6ed7459e` on 2026-12-08. Before: [the answer re-judged by a string test](product-owner-answer.md).

## B. Rules on what the role may do at all

### B1. The kind's light read: "nothing else is proposed"

- **Where**: `roles/product-owner/role.yaml:25` (`intentions: [kind, note]`), `prompts/tasks/kind.md:20-22`, `roles/product-owner/code/kinds.go:49-125`.
- **What**: issues not read in full get one call, many at once, title and body only, no tools. The only answer allowed is a kind label.
- **Fires**: DomoticsCore [#175](https://github.com/JN0V/DomoticsCore/issues/175) (held-out `dc-175`), labelled `task`. The owner closed it: 16 to 24 bytes saved, a risk to sketches, the idea already measured and dropped on 09-27. The point `[worth-weighed]` scores 0 in every run of both arms, because the call cannot answer anything else.
- **Why added**: [#878](https://github.com/JN0V/workline/issues/878) (kinds missing on the backlog; tokens).
- **Human test**: nobody triages by sticking a type on a ticket without asking whether it is worth doing.
- **Recommendation**: **DELETE**. An issue with no kind gets a full read. ADR-0078 §5 lists this for deletion; [#2759](https://github.com/JN0V/workline/pull/2759) keeps it for runs with no issue due.
- **Held-out**: `dc-175`, one case (0.67 of 10), unreachable today.
- **Confidence**: high.

### B2. The role may close only a duplicate or an obsolete: `close-reason`

- **Where**: `internal/backlog/backlog.go:896`, `:1924-1926`; `prompts/policy.md:4-5`; `instruction.md:50`.
- **What**: a `close` with any other reason is dropped, even as a proposal to a person.
- **Fires**: conformance `never-not-planned`. On `dc-175`, even a full read could not propose "close: not worth it, measured and dropped"; only an `ask` is open.
- **Why added**: `b92c3a412` (2026-10-03), ADR-0018: refusing a need is a person's.
- **Human test**: deciding is the person's; recommending "not worth doing, here is why" is the core of the job.
- **Recommendation**: **LOOSEN**: a `close` as `not-planned` allowed in `propose` mode only, never done alone. The person's label decides.
- **Confidence**: medium-high.

### B3. A person's Need, Example and Validation are never touched; the role can only ask: `section-kept`

- **Where**: `internal/backlog/backlog.go:2564-2583`, `internal/backlog/spec.go:296-354`; prompt `instruction.md:166-173`, `:423-425`.
- **What**: a wrong line in a person's section cannot be corrected, nor a corrected text proposed for their yes. The only move is a question.
- **Fires**: workline [#1549](https://github.com/JN0V/workline/issues/1549): the Example said "every two hours at :47"; the workflow's cron is hourly. The role asked "Which is right? Please edit the Example". The owner sent it back: "neither question needed him, the workflow answers the clock". Same shape in `wl-2512` (four questions, "none needed him", answered yes to all four 2.5 days later), `wl-1773`, `wl-2188` `[no-settled-question]`.
- **Why added**: ADR-0038, ADR-0018: a person's words are theirs.
- **Human test**: a product owner fixes a factual slip and says "I set the cron to hourly, per the workflow; shout if wrong". They do not hand the author homework.
- **Recommendation**: **LOOSEN**: on a person's section the role may propose its corrected text with the fact it rests on (the `propose` mode and the accepted label exist: one click). Prompt: ask only what neither the issue, its comments nor the repository settles.
- **Held-out**: the largest class: `wl-1549`, `wl-1773`, `wl-2512`, half of `wl-2188`. About 3.5 cases, 2.3 of 10 at stake. How much a rule change wins there is **unsure**: part of it is the role's own judgement.
- **Confidence**: medium.

### B4. "A threshold: no reason anywhere, `ask` for the number"

- **Where**: `instruction.md:92-95`, `:222-224`.
- **Fires**: workline [#2317](https://github.com/JN0V/workline/issues/2317), a turn cap with no number. The role asked. The owner's answer: "40 turns a call, the tester's cap". Held-out `wl-2317` `[cap-from-the-repository]` asks for a number with its reason from the repository, for the reporter to confirm.
- **Why added**: [#2228](https://github.com/JN0V/workline/pull/2228) (2026-11-26).
- **Human test**: a product owner proposes "40, like the tester's cap; ok?", not "what number?".
- **Recommendation**: **LOOSEN** the wording: propose a number with its reason; an open ask only when nothing gives one.
- **Held-out**: `wl-2317`, half a case.
- **Confidence**: medium-high.

### B5. Split: off by default, 2 to 6 parts, once, never a part, a bug only after its tests

- **Where**: `role.yaml:131`; `internal/backlog/backlog.go:2765` (`maxChildren = 6`), `:2770-2866`, `:2006` (`already-split`).
- **Human test**: a product owner splits when it helps, and re-splits a part still too big.
- **Recommendation**:
  - **KEEP** `split-sections`, `split-title`, the `split-after` cycle check (form facts the forge needs).
  - **LOOSEN** `split: off` to `propose` by default, which removes the need for A3 and `too-big-unasked`.
  - **LOOSEN** `already-split`, `split-depth` and the cap of 6 to proposals.
  - **KEEP** `bug-tests-first` for now ([#1212](https://github.com/JN0V/workline/issues/1212)); unsure.
- **Confidence**: low-medium; no held-out case hinges on it.

### B6. Caps per run and "once"

- **Where**: `role.yaml:119-133`, `backlog.go:1308-1341` (`act-cap`, `moved-cap`), `role.yaml:70` (`proposals-max`), `:124` (`rounds: 3`), and the `-once` rules.
- **Recommendation**: **KEEP** the close caps, the `undone-max` demotion, `proposals-max`, `rounds`, and the `-once` and `-kept` rules (a person's value stands; the person's attention). **DELETE** the `ask`, `refine`, `ready`, `sources` and `kind` caps once one issue a call merges: they can no longer fire.
- **Confidence**: medium.

### B7. Comments cut before the role reads them

- **Where**: `roles/product-owner/code/productowner.go:50-53` (`bodyMax = 3000` characters a comment, `commentsMax = 5`), `:1608-1627`.
- **What**: a comment over 3,000 characters is clipped. Not removed by [#2759](https://github.com/JN0V/workline/pull/2759), since the agent has no forge access.
- **Recommendation**: **LOOSEN**: a person's comments whole; cut only bots' and roles'.
- **Confidence**: medium (no firing looked for).

### B8. Prompt lines that mandate a form

| Line | Says | Recommendation |
|---|---|---|
| `instruction.md:72-73` | Need: "one line … never the issue's own words rearranged" | LOOSEN to "short" |
| `:82-85` | Validation as named Given / When / Then | keep as the form to write; never a reason to hold (A1) |
| `:180` | "short sentences, 25 words at most" | LOOSEN to "short sentences" |
| `:185-186` | fold "a list of more than ten lines" | LOOSEN to "fold what is long" |
| `:190-209` | "Never invent … Do not draft at all, and write instead `ask`" | KEEP "never invent"; LOOSEN "do not draft at all" (dc-191 `[drafts-validation]`) |
| `:61-64` | "Refine every issue you read … it is your work" | LOOSEN with A8: "nothing to add" is an answer |
| `:120-138` | what the line cannot write (CI files) | KEEP: a real guard, [#2297](https://github.com/JN0V/workline/pull/2297) |
| `:302-308` | `ready` "if evident" | KEEP; `wl-1892` is a miss of this judgement, not of a rule |

- The engine's task sentences repeat these in Go strings (`productowner.go:1279-1284`, `:1311-1326`, `:1349-1350`, `:1504-1578`) and tell the role what to conclude. They follow the recommendation of the prompt line they repeat.
- Each loosening above deletes sentences from a 4,666-word instruction.

## C. Rules to keep as they are

Facts only the engine proves, another role's judgement, or a person's word standing.

| # | Rules | Where | Why keep |
|---|---|---|---|
| 1 | `no-quote`, `sources-unknown` (file exists), `already-open`, `no-state`, `state-broken`, `workline-issue` | `backlog.go:1812-1830`, `:1942-1945`, `:2043-2047`, `:2330-2339` | provable facts; the quote check is the best guard against invention |
| 2 | Scope path exists (the check, not the rewrite) | `backlog.go:2390-2407` | the developer's bounds |
| 3 | `priority-kept`, `effort-kept`, `kind-kept`, `title-kept`, `undepend-theirs`, `set-aside`, `undone-here`, `demoted` | `backlog.go:1954-1968`, `:2008`, `:1111-1116`, `:1266-1272`; `kind.go:95-99`; `depend.go:375` | a person's value stands (ADR-0038) |
| 4 | `already-asked`, `already-proposed`, `reporter-bot`, `asks-spent` | `backlog.go:3402-3406`, `:1991`, `:1300-1307` | no second message before an answer |
| 5 | `reporter-outside`, `outsider-evidence`, `not-agreed` | `backlog.go:1273-1296`, `:3684-3704` | security: an outsider's words never act alone |
| 6 | `no-test-unanswered`, `proof-*`, `retest-*` | `proof.go:112-224` | stops a ready/no-test ping-pong |
| 7 | `spec-not-reviewed`, `spec-findings-open`, `spec-rounds-spent` | `spec.go:134-160` | another role's judgement, not a string test |
| 8 | Obsolete closing: announced, delay, second judge, `exempt` | `backlog.go:2267-2302` | a closing is the act hardest to undo |
| 9 | `parent-accepted-by-a-person`, `parent-part-open`, `parent-not-split` | `backlog.go:2004`, `:2063-2072` | ADR-0029: a person accepts |
| 10 | `depend-cycle`, `kind-unknown`, `priority-level`, `effort-level`, `size-person`, `unblock-to`, `developing`, one-line titles | `depend.go:195-223`, `kind.go:105`, `size.go:85-98`, `blocked.go:156-164` | converging facts |
| 11 | `close-beside-refine`, `ready-looks-done`, `once-a-run` | `backlog.go:1228-1235`, `:1118-1126`, `:1102-1109` | two acts of one answer that contradict |
| 12 | `untestable-label` hold | `backlog.go:2597-2599` | a project's own setting |
| 13 | `skip-unread`, `items-omitted` (import) | `coverage.go:208-310` | reported, never blocking |
| 14 | `assume-early`, `assume-undated`, `assumed-already` | `assume.go:324-350` | time facts; silence is never a yes |
| 15 | `scope-not-narrowed`, `scope-not-widened` | `blocked.go:166-168` | an unblock on an unchanged Scope crosses the same bound |

Rows 11 and 15 are engine conclusions close to judgement; kept for lack of a firing that hurt.
