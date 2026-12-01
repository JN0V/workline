---
type: reference
sources: [internal/engine/engine.go, internal/intent/intent.go]
verified: agent:claude-code
checked: faa99b1e2
status: draft
---
# Role contract — one run: check, apply, again

Part of the [role contract](role-contract.md): steps 4 to 6 of a run, after the first three of [one run](role-contract-run.md#one-run). The engine runs them in `internal/engine/engine.go`; the intentions are checked against the catalogue and applied in its order by `internal/intent/intent.go`.

## Check, apply, again

4. **Check — `post`.** Reads `in/` and, if present, `out/intentions.yaml`.
   Writes `out/verdict.yaml`. It guards what the AI must not decide (for
   example, the committer's `post` refuses a rewritten message that fails the
   same checks, or carries a secret). A question no check can answer, `post` does not answer: it
   writes it to `out/judge.yaml` (`{question, material}`), and once `post`
   passes, the engine puts it to a judge model at the best independence
   available from the agent (ADR-0005): `WORKLINE_JUDGE` when set, else
   another Claude model (Sonnet for work of Opus, Opus otherwise), else the
   same agent in a context of its own. A no refuses the proposal with its
   reason (`judged-no`), and the agent is asked again; a yes is reported
   (`judged`), with the level and both models. Asked again as often as the
   role allows and still refused, the files the refusals name are taken out
   of the patches, and what is left — some of the agent's own — is judged
   once more, without asking: passed, it is applied, and each file left out
   is a `left-out` finding with the refusal's reason. Still refused on an
   event whose steps all run (`fail-fast: false`, the shipped `schedule`),
   the step passes with nothing of the proposal applied but what `post`
   wrote in `out/on-block.yaml` (step 5), each refusal a
   warning ([ADR-0037, amended](../adr/0037-the-schedule-runs-every-step.md#amendment-2026-10-09-a-refused-proposal-is-said-not-failed)).
   So is it on a merge request for a role whose `merge-request-ai` is
   `ready`, refused once: never asked again, no stronger model (ADR-0051). A role listing `claim`
   among its intentions may give claims beside a patch, saying why it takes
   words out (the documentalist, ADR-0014): `post` reads them; alone, with no
   patch, they are refused, and they are never applied. A `post` that passes
   may narrow the proposals in `out/intentions.yaml` — a place it refuses
   taken out, the rest kept — rather than block for the whole task to be
   asked again (the documentalist, ADR-0014 step 4); what it leaves there is
   what is applied, held to the same catalogue and bounds. Where its pre
   gave the agent a worktree, `post` writes them from its diff, even when
   the agent answered none (ADR-0056); its closing words never fail the
   call there: a YAML list among prose is read alone, and words that do
   not read are kept for `post` to say (#746).

   **Questions `post` asks a judge** ([ADR-0065](../adr/0065-code-only-what-converges-language-knowledge-in-packs.md#1-red-for-the-right-reason-goes-to-judgement)).
   `post` may write questions as `pre` does, under `out/judge/<key>/`:
   `question.yaml`, `reads: true` allowed. The engine asks each with no
   `answer.yaml` yet, as `pre`'s, then runs `post` again with
   `WORKLINE_JUDGED=answered`; `post` may serve reads and ask again, 10
   rounds at most. With no agent, past the rounds, or once
   `ai-max-tokens` is spent, the answer is `{error: not asked …}`, for
   `post` to settle. The verdict read is the last `post`'s. The tester's
   red proof of a broken build is the one `post` that asks so
   ([missing name](../../roles/tester/docs/missing-name.md)).
5. **Apply.** The engine checks that `in/` still matches its digest, then
   validates the intentions against the catalogue, the role's `intentions` list
   and its `duties.writes`. An invalid intention set is refused whole. Valid
   intentions are applied in the catalogue's order — files first, then what
   depends on them, then what only informs — whatever order the agent used,
   and each one is recorded in `out/run.yaml` (`applied:`) as it succeeds.
   A role that keeps a backlog comes here with no intention too, when its
   `pre` did not end the run: each issue's state is read — a person's
   answer, an act undone — and written back (docs/spec/backlog-acts.md).
   A run that blocks applies nothing, but the kinds its role names in
   `on-block`, of its intentions: what only says why it blocks. Every
   proposal of those kinds is applied, the agent's or the role's own, on
   any event. The reviewer's (`comment`, `issue`): its summary comment,
   the record in it, its issues
   ([#226](https://github.com/JN0V/workline/issues/226)). The
   documentalist's (`comment`): each of its comments, as the docs to check on a merge request run without an agent, when a
   derived block's command fails or it cannot tell whether a source
   changed. The run still blocks; judged with `--no-apply`, they wait in
   `pending` like any other, for the applying job, which runs whatever
   the judge's outcome.
   A proposal `pre` made itself (`in/fallback.yaml`) and marked
   `on-block: true` is applied on a block too, whatever `on-block` names:
   a refusal written on its issue
   ([ADR-0059](../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#1-every-refusal-claim-wait-or-block-is-on-the-issue)).
   The agent's never is, marked or not. So is what a blocking `post`
   writes in `out/on-block.yaml`, removed before `post` runs, held to
   the role's catalogue and bounds: the tester's refusal of a test it
   wrote, on its issue.
   Applied by a job of the base once the merge request's branch moved on
   from the head judged (`--from-merge-request`), a run applies only the
   kinds its role names in `on-moved-on`, said (`moved-on`); none, nothing
   ([ADR-0044, amended](../adr/0044-the-apps-key-stays-with-the-default-branchs-runs.md#amendment-2026-10-15-the-review-of-a-head-the-branch-moved-on-from)).
   **In shadow**, after it (or after the run judged with `--no-apply`):
   a task `post` left in `out/shadow/in/task.md`, its kind in
   `out/shadow/in/task-kind`, is asked once, never again, its result
   changing nothing of the run's, a cap the call meets included; `post`
   runs again with `WORKLINE_SHADOW` (`answered`, or why not) to record
   it, and the line it leaves in `out/shadow/said` ends the summary (the
   reviewer's verifier, [#2308](https://github.com/JN0V/workline/issues/2308)).
6. **Again.** If `pre` took less than there was to do, it writes `in/more`:
   the findings it defers, one `<rule> <where>` a line. When the run passed
   and applied something other than a note, the engine then runs the role
   again, from step 2, in a new run folder that sees what was applied — five
   rounds at most. A `held` round goes on too, when it deferred something
   and applied it in the clone, with no merge request. The result adds up
   the rounds' calls and applied intentions; a later round's finding
   replaces an earlier one of the same rule and place, and a deferred one
   is dropped once the next round runs. A run judged with `--no-apply`
   applies nothing a next round could see: it goes round again only when,
   with `--open-merge-request`, the round proposed a merge request for a
   task no earlier round of the run proposed (the key of
   `out/merge-request.yaml`). The next round is told that task waits, as
   one open on the forge, and takes up what was deferred — on a gardening
   night, the docs judged in parts after those judged whole (ADR-0013,
   amended). Each round is a run folder to apply, listed in the result's
   `pending`, a merge request each.

   **Then.** A round that passed may name in `in/then` a task asked once
   the others are done: one round more, `WORKLINE_THEN` naming it, within
   what the run may still spend ([ADR-0048](../adr/0048-the-agent-reads-the-pages-the-reader-checks-flag.md)).
   That round may name the next; each task goes round once a run (the
   documentalist's `budget`, a doc over its budget, then `reader`).

   **A cap on tokens.** A role setting `ai-max-tokens` caps what one run may
   spend, every round, part and retry together: the fresh tokens, as the
   agents report them: the input not read from cache, cache writes
   included, and the output. Cache reads are kept apart in
   `out/calls.jsonl` (`tokens-cached`), never counted: an agent that loops
   reads its context back each turn, at a tenth of the price
   ([ADR-0056](../adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md#caps)).
   It is checked before each
   call against what was spent, never estimated, so the call that crosses it
   is paid; the agent is asked nothing more, and the run says so
   (`ai-max-tokens`, a warning): what is left waits for the next run. 0 or
   unset, no cap.

   **A cap on the wait.** A role setting `ai-max-seconds` caps how long one
   run waits on its agents, from its first call: every round, part, retry
   and judge together ([ADR-0050](../adr/0050-each-act-has-its-moment-and-a-wait-budget.md)).
   Each call may take what is left at most, its role's `model.timeout` when
   shorter; the answer that crosses it is not waited for, a child of the
   agent's still holding its output given 1 s more. Nothing more is asked,
   and the run says so (`ai-max-seconds`, a warning); the role's post
   judges as if the agent had not answered. 0 or unset, no cap; the
   committer's is 30. An agent that works in a worktree is killed with
   its process group, and the call is marked `time-cut` in
   `out/calls.jsonl`, for post to read.

   **A cap on turns.** A role setting `ai-max-turns` is told to an agent
   that loops: `claude`'s `--max-turns`, a command's `WORKLINE_MAX_TURNS`.
   It holds one call. The turns it reports land in the call's `turns`;
   post judges each call's, and the record keeps the run's sum
   ([ADR-0056](../adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md#caps)).
   0 or unset, none told. Reached in a worktree, its edits are its
   answer; out of one, a call that stopped before it wrote its answer is
   an answer unread, its cap said, asked again once
   ([#1194](https://github.com/JN0V/workline/issues/1194)).
