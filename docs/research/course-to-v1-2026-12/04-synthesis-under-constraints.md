# Synthesis under the maintainer's constraints

Part 4 of 10 of [the course to V1](../course-to-v1-2026-12.md), kept whole as written on 2026-12-04.
The three analyses above, weighed under the maintainer's constraints: GitHub, GitLab and local forges; free and reliable borrowings only; low lock-in to a forge or a model provider.

**Conclusion.** Keep the mechanism, cut the scope, measure outside workline. Under your constraints nothing on the market replaces the engine: every orchestration candidate is GitHub-only, and they all lean on the forge's cron, which workline measured as broken. Borrow formats and patterns, not runtimes.

## 1. Agreement and disagreement

**All three agree:** keep the guards (committer, gates, propose/apply, red-first, bounds, conformance, a main nobody bypasses); 1.0 is a guarded line for one maintainer; prove it outside workline.

| Disagreement | Right | Evidence |
|---|---|---|
| Use the forge's scheduling | Critique | `schedule-probe` ran 167 times of about 9,000 due; crons fire in 1 to 12% of slots (ADR-0075). gh-aw's docs: "schedule expressions convert to cron", so the same scheduler. |
| The own merge queue breaks "borrow first" | Critique | GitHub's queue needs an organisation; your three repositories are a user's. ADR-0075 §7 already steps aside for a native queue. |
| Freeze and shrink orchestration | Critique, mostly | Code-to-prompt moves won 0 of 3 (ADR-0077). On workline, line developer PRs merged went from 45 to 75 week on week, session PRs from 105 to 31 (my count). |
| Self-hosting proves little | Fable | DomoticsCore: 31 line PRs merged 11-23 to 11-26, none since; about 20 open, none labelled accepted (my count). |
| "Building our engine is justified" is outdated | Borrow, half | True for a GitHub-only user; false under your forge constraint. |

**One point none raised:** the tick is now a long job holding a runner, about 1,440 runner minutes a day on a private repository (`docs/tick.md`). It is free on public repositories only.

## 2. Candidates

| Candidate | Free | Reliable | Forges | Models | Verdict |
|---|---|---|---|---|---|
| Forge cron | yes | GitHub: no, measured; GitLab: not measured | each its own | n/a | restart only on GitHub; the beat on GitLab and local, behind `workline tick` |
| gh-aw (orchestration, propose/apply) | tool free; inference and Actions minutes paid | GA 10-28; no measure of ours | GitHub only | Copilot, Claude, Codex, Pi; Gemini marked deprecated; base URL and custom command | keep our own |
| Copilot agent, Claude Ship | paid plans; Ship is Team/Enterprise, partly beta | not measured | GitHub; `/ship` elsewhere cannot reply or read CI logs | Copilot's list; Claude only | no |
| Merge queue | GitHub native: organisations; GitLab trains: Premium; Mergify: free for open source | not measured | one forge each | n/a | keep the thin own queue, native first; strict off makes it moot |
| Agent Skills format | yes, open standard | 46 clients (`docs/research/skills.md`) | any | Codex, Gemini CLI, Copilot, Cursor; Qwen not confirmed | borrow the format, keep the words and held-out cases |
| AI review | CodeRabbit: free for open source, hosted; PR-Agent: open source | no measure of ours | PR-Agent: GitHub, GitLab, Bitbucket, Azure, Gitea | PR-Agent: any, via LiteLLM | keep our reviewer; PR-Agent as a bench arm only |
| Learning loop (Warp's pattern) | a pattern | vendor-reported only | any | any | borrow the pattern, after 1.0 |

- **Forgejo no longer costs nothing:** a 293-line script, tried on a mock only, merge policy unanswered, yet 6 fixes merged from 11-26 to 12-01. Freeze it as untested until 1.0.
- **workline's own model independence is unmeasured:** all 982 evaluation rows are `claude`.

## 3. Course for V1

- **Keep:** guards, the tick, the thin queue, propose/apply, the four roles and their held-out cases.
- **Cut scope:** documentalist, auditor and inspector take bug fixes only; Forgejo frozen.
- **Freeze:** new states, markers and settings (ADR-0077 §5); no runtime swap before 1.0.
- **Borrow:** Agent Skills format, native queues where they exist, forge cron as restart.
- **Order:** re-score, unblock DomoticsCore, error branches in the hot files, then the GitLab beat.

| Checkpoint | Pass | If it fails |
|---|---|---|
| 12-11: held-out re-score of the four roles (5, 6, 6, 5 on 11-25) | each ≥ 7 | the date is not credible: all work goes to the lowest role's first cause |
| Weekly: DomoticsCore | ≥ 10 line PRs merged, median green-to-label under 24 h | green but unlabelled: your label is the limit, batch it daily; not green: fix the line there first |
| Weekly: liveness | 0 idle hours with Ready non-empty; runs per merged PR falling | fix the loop; do not return to cron |
| 12-18: mechanics share of bug issues | under 70%, fix commits ≤ 35% | Fable's point wins: delete the least-used state path instead of fixing it |
| 01-01: GitLab and models | one issue to a merged request on a schedule's tick; one held-out pass on a non-Claude agent | ship 1.0 as "GitHub and local, Claude measured"; your decision |

## 4. What would change this

- GitHub makes `schedule` reliable, or opens its queue to user repositories: drop the loop or the queue.
- gh-aw or an equal runs on GitLab and locally: borrow it as the runner.
- The mechanics checkpoint fails two weeks running: shrink the mechanism.
- Private repositories become the main case: the loop is no longer free.
- PR-Agent matches our reviewer on held-out cases at fewer tokens: borrow it behind an interface.

**Unsure:**
- Why DomoticsCore stalled: I counted, did not diagnose.
- "Copilot Agent Merge" on 10-28 (I found a VS Code preview only) and "Copilot Automations" (not found).
- GitLab Free's schedule limits; Mergify and Trunk terms.
- PR-Agent's licence (AGPL per an aggregator) and upkeep (now community-owned).
- Qwen and DeepSeek on gh-aw: plausible by base URL, not documented.
- The critique's token medians: not recomputed.

Sources: [gh-aw engines](https://github.github.com/gh-aw/reference/engines/), [gh-aw schedule syntax](https://github.github.com/gh-aw/reference/schedule-syntax/), [gh-aw FAQ](https://github.github.com/gh-aw/reference/faq/), [gh-aw GA](https://github.blog/changelog/2026-10-28-github-agentic-workflows-generally-available), [Claude Ship](https://code.claude.com/docs/en/claude-ship.md), [/ship](https://code.claude.com/docs/en/ship-command.md), [GitHub merge queue](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/merging-a-pull-request-with-a-merge-queue), [Copilot third-party agents](https://docs.github.com/en/copilot/concepts/agents/about-third-party-coding-agents), [Mergify pricing](https://mergify.com/pricing), [PR-Agent](https://github.com/qodo-ai/pr-agent), [Forgejo Actions](https://forgejo.org/docs/latest/user/actions/reference/), [Warp's pattern](https://claude.com/blog/how-warp-builds-self-improving-agents-on-claude).

Repository evidence, read at origin/main `147bf70ee`: `docs/research/reliable-schedule.md`, `docs/adr/0075-urgent-work-first-and-a-merge-queue-of-our-own.md`, `docs/adr/0077-each-decision-where-it-can-be-proven.md`, `docs/tick.md`, `docs/ci-forgejo.md`, `docs/research/diagnosing-a-role-findings.md`, `tests/evaluation/results.tsv`.

---

Previous: [Borrow first: what the ecosystem ships](03-borrow-first.md) · [Index](../course-to-v1-2026-12.md) · Next: [Four questions: the cut, skills, scope, a real repository](05-four-questions.md)
