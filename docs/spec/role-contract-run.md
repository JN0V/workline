---
type: reference
sources: [internal/engine/engine.go, internal/agent]
verified: agent:claude-code
checked: faa99b1e2
status: draft
---
# Role contract — one run: check, prepare, propose

Part of the [role contract](role-contract.md): the first three steps of a run. Steps 4 to 6, check, apply and again, are in [role-contract-apply.md](role-contract-apply.md). The engine runs them in `internal/engine/engine.go`; the agents, how their answers are read and mended, are in `internal/agent`.

## One run

```
run-role <name> --event <event> [--ai <agent>|none]
```

Three trust zones, in the order the Linux Foundation uses for its issue triage:
**prepare** (trusted, no AI), **propose** (the agent, untrusted, no write
token), **apply** (trusted, no AI key).

1. **Check.** The engine reads `role.yaml`, verifies `requires`, creates a run
   directory with `in/` and `out/` inside the repository's git directory
   (`.git/workline/runs/<id>/`, so a run never shows up as a change), and
   writes the merged settings to `in/settings.json` — a level laid over the
   defaults first, picked by the role's own setting, else the project's
   `autonomy`, else the role's default; `by-level` and `level-from` beside
   them ([role-adapting.md, "Levels"](role-adapting.md#settings)).
2. **Prepare — `pre`.** Gathers what the role needs into `in/`. If a decision
   needs judgement, it writes the question to `in/task.md`. No `task.md`, no AI
   call: the AI is paid for decisions, not for routine. It may also write
   `in/fallback.yaml`: the proposals to use when no agent answers — the
   documentalist's derived blocks, for example; one marked `if-answered:
   true` is written only when the agent's answer was read (the product
   owner's record that it read an issue). And `in/task-kind`: one word
   naming the kind of question, when `model.tasks` asks something else of it.
   And `in/cuts`: what it cut of the task past one of its caps, one a line
   — what, from what size to what cap, the setting that raises it
   (`verdict.SayCut`); the engine says each as a warning of the run,
   `input-cut`, so the person reads it too, not the agent alone
   ([#1159](https://github.com/JN0V/workline/issues/1159)).
   The engine then records a digest of `in/`.

   **In parts** (ADR-0009). A question too large for one call is written as
   several instead: `in/parts/<name>/task.md`, each whole in itself, and no
   `in/task.md`; or several lenses on one change, each a question of its
   own (ADR-0020), or all of them in one part (`lenses-together`, #147).
   The engine asks each part in a context of its own, one after the other,
   on the tier `model.tasks.part` names, each call counted and kept like
   any other, named by its part (`for: <name>` in `out/calls.jsonl`); a part answers only what the role's
   `part-intentions` name — `claim`s when it names none, a reviewer's lens
   `finding`s (and the intent lens `scenario`s), the inspector `triage`s — which are never applied: they inform. The answers are put
   back as `in/parts/<name>/answer.yaml`, and `pre` runs again, with
   `WORKLINE_PARTS=answered`, to put them together — no AI — and write the
   one question that follows, `in/task.md`, or none. Only then is the digest
   recorded. A part that fails, or answers what it may not, is said
   (`part-unanswered`), never read as an answer, and why is written beside
   its task, `in/parts/<name>/unanswered`, its first word the kind of
   failure (`unavailable`, `spent`, `invalid`, `refused`); a lens proposing
   anything but findings is refused besides (`intention-refused`). An answer
   that reads not at all is asked for again once, as the main question's
   (step 3), when the role asks again at all (`promote-after`): the call
   counted like any other, said (`part-asked-again`), the answer not read
   kept as `out/unread-answer.txt`; still unreadable, the part fails. One
   broken in places is read claim by claim (`part-partly-read`), an item
   starting only at a line `- claim:`, so a pasted line starting with `- `
   stays in the claim it is in; without an
   agent, no part is asked, and `pre` runs again with none answered.

   **Questions for a judge** (ADR-0020). `pre` may then write questions
   only a judge answers, one each: `in/judge/<key>/question.yaml`,
   `{question, material}`, and `author`, the model whose work is judged
   when an earlier run's agent did it (an issue announced obsolete,
   ADR-0024). The engine asks each apart, at the best independence
   available from that author, else from the agents that answered the run
   (as in step 4), writes its answer beside it — `answer.yaml`, `{yes, why, model,
   judge, author, level}`, or `{error}`; the call kept with the run's,
   `out/calls.jsonl`, named by its question (`for: judge/<key>`) — and runs `pre` again with
   `WORKLINE_JUDGED=answered`, to read them. A no refuses nothing there:
   `pre` reads the answers one by one (the reviewer drops a finding judged
   no; the product owner keeps an announced issue open). Without an agent, or once `ai-max-tokens` is spent, none is asked;
   the agent unreachable, the rest are not either.

   **A judge that reads** (ADR-0045). A question saying `reads: true`
   lets its judge answer `read` items instead of a verdict (a file's
   `path` and `lines`, a definition's `name`, a word to `grep`), `unsure`,
   or a no with the `quote` it rests on; its answer then holds `reads`,
   `unsure: true`, or `yes` and `quote`. `pre`, run again, may serve
   those reads and ask the judge again: it rewrites the question and takes
   its answer away (`answer-<n>.yaml` keeps it). The engine asks again,
   apart, every question whose answer `pre` took away, then runs `pre`
   again: 10 rounds at most, past which such a question is answered
   `{error: not asked}` for `pre` to settle; every judge answers once
   before any is asked again. The reviewer's code review is the one role that reads so
   ([reviewer](../../roles/reviewer/docs/judge.md#when-the-judge-reads)).
3. **Propose — agent.** Only if `in/task.md` exists and `--ai` is not `none`.
   The agent runs on the model the grid resolves for the role's `model` needs
   (`model-grid.md`), receives the facets and `in/task.md`. It runs read-only
   and writes one file: `out/intentions.yaml`. The agent's proposals replace
   the fallback ones of the same kind — for patches, only those of the files
   the agent's patches touch; fallback proposals of other kinds stay. A
   fallback patch given as a diff (the documentalist's derived blocks, with no
   line of context) is never replaced: it is applied after the agent's.
   With no agent, or none that answered, the fallback proposals are used alone.
   An answer that cannot be read as proposals (`agent-invalid-output`, with
   what the YAML reader said) is asked for again once, the tester's up to
   three times, on the same tier, with that error, when `post` did not block, or blocked for a role that never
   asks a refused answer again (`promote-after: 0`); a final block, never:
   nothing of it was judged, and a quote left unescaped is a slip, not a
   refusal. The documentalist's `post` passed with no proposal, and such a
   doc was judged again, whole, the next night (DomoticsCore, ADR-0014
   step 4); the tester's blocked, no test written, and no second call was
   made ([#761](https://github.com/JN0V/workline/issues/761)). The answer
   not read is kept as `out/unread-answer.txt`; `post` is told why it did
   not read, `WORKLINE_AGENT_UNREAD`; why the engine refused the answer's
   proposals whole, `WORKLINE_AGENT_REFUSED`; why the agent was not asked,
   its prompt over the role's context budget, `WORKLINE_AGENT_OVER_BUDGET`
   ([#1017](https://github.com/JN0V/workline/issues/1017)); else, the
   agent asked and its answer read, `WORKLINE_AGENT_ANSWERED=true`: what
   it holds, or lacks, is the agent's word.
   A block whose verdict says `again: true`, one the answer can mend
   (the tester's tests that do not pass the project's lint,
   [#964](https://github.com/JN0V/workline/issues/964), or do not build,
   [#1048](https://github.com/JN0V/workline/issues/1048)), is asked again
   the same way, for a role with `promote-after: 0`, with its findings:
   the asks an unread answer gets, shared, never more: one, the
   tester's three, each with its reason. The answer refused is kept as
   `out/refused-N.yaml`, N the ask.
   An item holding several keys where one kind goes, or none, is refused
   so too, the keys named: several kinds, an item each; a key no kind is
   named by, the role's kind whose shape holds it, under which it goes (a
   lens wrote a finding's `decision` and `cause` as an item of their own,
   #493). Beside a diff under `patch`, a `file` or `path` naming the file
   the diff changes, and a `content` that is the text the diff gives its
   new file, say nothing more: they are left out, said (`answer-mended`),
   and the item read; one that says otherwise is refused, named (#1148).
   Text before the list, no fence around it, is never cut off: it may be
   a proposal written with no `- `; the answer is refused, asked again,
   as one holding a line that opens on a kind outside its fenced list.
   What lies between the first and the last fence is read as an answer of
   its own: a fenced `[]` says nothing to propose, as a bare one does
   ([#2281](https://github.com/JN0V/workline/issues/2281)).
   The output contract asks for text holding code, quotes, a backtick, `: `
   or ` #` as a YAML block scalar (`|`), which takes code as it is; the
   request again repeats it (#138). YAML, not JSON: code wrapped in JSON
   comes out worse (docs/research/portability.md).
   Before any of that, the engine mends three slips agents keep making, in
   the one place every role's answers are read (`agent.Mend`), and says
   what it mended (`answer-mended`, the answer as it came kept in
   `out/agent-answer.txt`): code quoted with its tabs under a block
   scalar — its first line starting with a tab, or lines pasted at the
   start of the line — which the YAML reader refuses as indentation, is
   indented with spaces, and given an indentation indicator (`|2`) when
   its first line starts with a tab, the text of the block kept as
   written (PR #157); this only when the answer does not read for that
   reason, and never tabs indenting the YAML itself. A value opening on a
   quoted phrase and going on after it (`title: "60 minutes" is unclear`),
   which the reader refuses, is read whole, its quotes kept, when the
   answer does not read for that reason (#128), never a line of a block
   scalar; one closing on the quote it opened with, its inner quotes
   unescaped, is asked again. An answer holding both slips has each
   mended in turn. A plain value
   followed on its line by ` #…`, which the reader would drop as a
   comment, is read whole, as written, when it is free text — several
   words, or a `#` stuck to what follows (`#20`) — while a single word
   annotated `# a note` (a severity, a path) keeps only its value (#156).
   Read whole rather than asked again: the text on the line is exactly
   what the agent wrote, a quote included, and asking costs a call that
   may repeat the slip.
   *Claude Code runs without tools, save in a worktree a role's `pre`
   made (the developer's, [ADR-0056](../adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md)):
   there it reads, edits and runs commands, and `post` bounds its diff;
   and save in a read tree (`readtree`, the tester's under `claude`,
   [ADR-0063 §8](../adr/0063-every-open-issue-is-due-waiting-or-done.md#8-one-code-picker-and-tools-where-the-agent-has-them)):
   there it reads and searches only (Read, Glob, Grep), inside the tree alone, each file it read
   logged with its call. A `cmd:` agent never sees a read tree.
   On Linux its shell boxes each command with bubblewrap and socat: either
   missing, or a container that lets no namespace be made, the agent is
   unavailable, the finding naming what to install, rather than an agent
   whose commands all fail ([#900](https://github.com/JN0V/workline/issues/900),
   [#906](https://github.com/JN0V/workline/issues/906)).
   It runs apart from a Claude Code session it may be started from: that session's variables are dropped
   ([measured](../research/claude-session-env.md)). A `cmd:` agent is not
   sandboxed, so read-only is its command's promise, not the engine's.*
   **The tester's second reader**
   ([#2326](https://github.com/JN0V/workline/issues/2326)). The tester's
   first answer of a run holding a patch, on an issue or a schedule,
   on its ordinary task (never a task kind from the role's settings),
   is read once before `post` proves it: a reader, the tester's
   `second-reader.md` facet, answers one `note`, `NO OBJECTION` or
   `OBJECTION:` and the cheapest wrong change to the code a test would
   still pass on. It runs in `second-reader/`, reads only (read tools in
   the tester's read tree, else its task alone), its task cut from the
   end to fit the context budget; an answer not read is asked again
   once. An objection asks the tester once more, the first answer kept
   as `out/refused-0.yaml`; that second answer is the one proved. The
   reader failing, or the second answer, leaves the first proved as it
   is, why written in `second-reader/out/not-read.txt`. A note that
   neither objects nor says `NO OBJECTION` counts as no objection, and
   is written there so too.
