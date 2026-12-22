# Principles

The rules every role, spec and line of engine code follows; an unclear
choice is settled against this page.

## Above all

0. **Keep it simple.** Among changes that keep principles 1–15, the
   simplest that meets the need wins; a change is weighed by what it adds
   to the code, not by how much it claims to handle.
   - **Agents read, the engine measures.** Between two agents the engine
     passes text through unedited, at most cut to a budget; it decides on
     what it measures and on keys (labels, markers, fields, paths in
     backticks), never on free prose it parsed or composed. It never
     guards a role's judgement with a check on its prose: a role that
     may misjudge is held by its prompt, its evaluation cases and what
     it writes where the person looks
     ([ADR-0077 §2](adr/0077-each-decision-where-it-can-be-proven.md#2-judgement-in-the-prompt-with-read-tools)).
   - **Nothing new without a real case** (principle 7): a new rule,
     setting, state, field or file says in its issue why something
     simpler fails.
   - **A footprint is an estimate and an alarm.** Well past it, the
     builder says so on the issue and asks; the design is rethought, not
     finished.
   - **When a change breaks something elsewhere, remove code before
     adding more**; the case principle 7 asks for is still added.

## Who decides, who works

1. **People at both ends, the machine in between.** People state the need, how
   the result is verified and who validates it; they accept the result, or
   write beforehand the narrow class the line accepts for them.
2. **One role, one human job.** Each role holds the job, craft and scope
   of a human role, and hands over, like a post on an assembly line.
   Unsure what it should do? Ask what a human in that post would do
   ([ADR-0066](adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md)).
3. **Each role reads only what it needs.** No catch-all constitution; a context
   budget per role.
## Checks, AI and the forge

4. **Tools for what converges, AI for judgement.** Scripts do what is
   mechanical and converges
   ([ADR-0065](adr/0065-code-only-what-converges-language-knowledge-in-packs.md)).
   For now, where code would make a role rigid, the AI goes first
   ([ADR-0066](adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md)).
   A part moves between code and prompt, either way, only on a failing
   case or a held-out measure, its tokens stated
   ([ADR-0077 §4](adr/0077-each-decision-where-it-can-be-proven.md#4-a-move-between-code-and-prompt-is-proven)).
   A new role starts as a prompt on the engine's plumbing, safe and
   observed from day one
   ([ADR-0068](adr/0068-the-line-steps-back-on-its-own-drift.md#2-prompt-first-code-what-converges)).
5. **Its checks work without AI.** No model, no quota, no network: every
   check on converging facts still runs and still blocks; the agent stays
   a choice. Relaxed for now: a role need not work with agent `none`
   where that makes it rigid; with `none` it says what it skipped
   ([ADR-0066](adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md)).
6. **The agent proposes; the forge's guards decide.** What an agent writes
   reaches the default branch only through the forge's guards — protection,
   required checks, review, the merge policy — which hold whoever pushes.
   Where the forge splits rights natively, as in CI, the agent's step holds
   no write token; a separate step applies its proposals.
7. **A rule that matters is a check.** A rule written only in prose is a wish.
   A defect that got through ends as a conformance or evaluation case
   failing without its fix. The case is the default; a rule code, a
   setting or a marker (a label or comment the engine reads) is added
   only where a case cannot hold the defect, and its issue says why
   ([ADR-0068](adr/0068-the-line-steps-back-on-its-own-drift.md#3-principles-4-and-7-reworded)).
   A defect of judgement ends as an evaluation case, its fix most often
   a prompt line; a conformance case, its agent scripted, proves
   mechanics only
   ([ADR-0077 §1 and §2](adr/0077-each-decision-where-it-can-be-proven.md#1-mechanics-in-tested-engine-code)).
## Scope and reach

8. **Stay on the task.** Anything found outside the task's scope is handed
   to the role whose scope it is, not fixed on the spot.
9. **Cut cascades.** Only direct consequences are handled in a change; the rest
   is listed and due at a chosen moment.
10. **Same everywhere.** A role runs the same on a laptop, in GitHub Actions, in
    GitLab CI or on a server, with any coding agent.
11. **Few dependencies.** Single binaries, pinned; nothing pulls a tree of
    packages into a job that holds tokens.
## Failing, borrowing, guessing

12. **Fail loud, never pass silently.** A check that did not run, a setting
    that is missing, an outside service that failed: each is said, and none is
    read as a pass.
13. **Borrow before building, and while running.** Look for what the
    forge or ecosystem has, in their words: use it; if it fits partly,
    complete it; replace it only when it cannot be, and say why. A role
    brings judgment, not screens the forge has.
14. **Automatic where it can be, written where it cannot.** What the
    machine can do, it does, without being asked. What needs a person is
    written where they look — what to do, why, and how — never left in a
    job's log or in someone's memory.
15. **A guess may only pass.** A check on converging facts may block.
    A heuristic may pass a case it is sure of; its miss goes to
    judgement, never to a block nor a silent pass. Language knowledge
    is data in packs, not engine code
    ([ADR-0065](adr/0065-code-only-what-converges-language-knowledge-in-packs.md)).
