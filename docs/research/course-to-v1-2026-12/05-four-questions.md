# Four questions: the cut, skills, scope, a real repository

Part 5 of 10 of [the course to V1](../course-to-v1-2026-12.md), kept whole as written on 2026-12-04.
The maintainer's four questions: is the engine badly cut, skills or prompts, the minimal scope, and which real repository proves it.

**workline: four questions, measured at `origin/main` 147bf70ee**

**Conclusions**

1. The engine is badly cut, but not where you point: the tick and the clock are already separate and quiet. The defect is decision mixed with forge reads in a few giant functions, and an engine that names roles.
2. The earlier "no" to skills was right about loading and wrong about the format. The answer is prompts packaged as skills, activated by the engine; it moves no score.
3. "Nothing shipped" is wrong: too much ships. Freeze a four-role line for two weeks, stop the line building itself, and measure. I cannot promise 8/10 in that time.
4. DomoticsCore has enough stock, and it is waiting on your label. TraceGlass does not. Add a replay on your Unciv fork for held-out evidence.

## 1. Engine decomposition

**Where your feeling is wrong**
- **The tick is already a unit.** `internal/tick` is 457 lines, one function `Due(options)`, no agent, nothing written. Its tests run alone in 0.1 s, and it took 1 fix since 11-20.
- **The clock exists too.** `internal/clock` is 38 lines with no imports.
- **Pieces do test alone.** `line` runs in 0.8 s and `engine` in 9 s; there are 75.9k test lines and 2,536 conformance cases.

**Where it is right**
- **Giant functions mix reading and deciding.**
  - `stepOf` in `internal/line/states.go` is 369 lines and takes a forge handle; `states.go` is the most-fixed file, with 33 fixes since 11-06.
  - `engine.run` is 423 lines, `backlog.Decide` 418, and the product owner's `Pre` 1,111.
  - 24 functions pass 200 lines; `engine.go` is 4,649 lines.
- **The engine names roles.** I count 55 role names or role markers in `internal/engine` code and 41 in `internal/line` (a grep, so approximate).
- **Roles import the orchestrator.** The product owner imports `engine` and `line`; each V1 role imports 17 to 22 internal packages.
- **Fixes cross packages.** Of 92 code fixes since 11-20, 33 touch two packages or more; engine with forge is the top pair (8).
- **The repository says it too.** "The engine was a cause in every role" (`docs/research/diagnosing-a-role-findings.md`).

**The cut**

| Unit | Contract | State today |
|---|---|---|
| clock | `Now()` | done; 44 direct `time.Now()` calls remain outside it |
| due (the tick) | options in, jobs due out, pure | done |
| state | gather facts, then a pure `decide(facts)` giving state and step | missing: one function does both |
| forge adapter | 12 core methods, about 35 optional interfaces | wide; freeze |
| role runner | check, prepare, propose, judge, apply; names no role | names roles |
| guards | committer, gates, test check, bounds; import no engine | mostly true |
| role | its pre, post and prompts; imports the kit and contract only | imports engine and line |

**Recommendation:** no general re-cut before V1; it would delay it, since V1 is role scores. Make one cut now: split `stepOf` into gather and decide, replayed on the existing simulator. Take role names out of the engine only as fixes touch them. Do no tick work.

## 2. Skills or prompts

**What a skill is**
- **The format:** a folder with `SKILL.md`; frontmatter `name` and `description`; optional `scripts/`, `references/`, `assets/`.
- **Three tiers of loading:** the description at start, the body on activation, other files on demand.
- **Two activations in the standard's client guide:** the model chooses, or "the harness handles the lookup and injection, so the model receives skill content without needing to take an activation action itself".

**The earlier "no"**
- **Right:** a role's instruction must be in every run. Model-chosen loading would make the role's own mission optional. workline also runs Claude with a closed tool list (`internal/agent/claude.go:78`), where the Skill tool is probably absent; that is my inference, the docs are silent.
- **Wrong:** it took the default activation for the format. The repository already does the other one: `skills/five-whys/SKILL.md` is in the format, triggered by the engine and given whole. ADR-0072 writes the same boundary.

**Who loads skills** (vendor docs, read today)
- Claude Code, Codex, Gemini CLI, and Copilot's CLI, cloud agent and code review all load `SKILL.md`.
- Their folders differ; only `name` and `description` are portable.
- Claude Code documents `/name` in headless mode. I found no official statement that `codex exec` or `gemini -p` activate a skill on their own.

**Gain and loss**
- **Gain:** a person can run a role's prompt in any of those agents without the engine. That is all: all 982 rows of `tests/evaluation/results.tsv` are Claude, so portability across models is unmeasured either way.
- **Loss, if the agent loads it natively:** guaranteed activation, the closed tool list and propose/apply, and the object the bench scores.
- **A skill carries only the prompt.** The four roles have about 1.4k lines of prompt against 3k to 10k lines of Go each.

**Recommendation:** prompts packaged as skills, engine-activated: two frontmatter lines per role instruction, lenses as references. A day's work, after V1. Never native activation for a role that must run.

## 3. Minimal scope, fast

**Two corrections**
- **Too much ships.** 24 releases in 14 days and 693 pull requests merged on workline in 30 days. DomoticsCore received 13 pin bumps and no line merge since 11-27, against 35 in the two weeks before. Ten versions in six days means no two days measure the same line.
- **8/10 in two weeks is not a scope question.** Scores were 5, 6, 6, 5 on 11-25, with no re-score found. The replay sets hold out no case (`docs/research/diagnosing-a-role.md`: "tunes and judges at once").

**In**
- **Roles:** product owner (refine only), tester, developer, reviewer; committer and gates as guards; the judge.
- **Forges:** GitHub and local.
- **Mechanisms, frozen as they are:** states, tick, propose/apply, red-first, bounds, your label.

**Out for two weeks** (a fix only if it blocks the chain)
- Documentalist (13.9k lines), auditor and its sample, inspector, wake.
- Backlog acts beyond refining, the board, Forgejo, the GitLab beat.
- Skills, layout moves, new ADRs.

**Rewrite from scratch:** no role. Code-to-prompt moves won 0 of 3 at 1.6 to 2.8 times the tokens. The product owner's `Pre` is the candidate after the measure; I did not read it line by line.

**Self-hosting: stop it for the window**
- **Why:** workline opened 610 issues in 30 days against 9 on DomoticsCore.
- **Pin** one version on the measured repositories for 7 days; release weekly.
- **On workline:** loop in dry run, wake and auditor issue creation off, guards and your label kept. Changes come as session pull requests, only for a defect seen in the measure, each with a failing case.
- **Locally:** the role chain on a clone with the local forge over a fixed set of real issues, judged; minutes a turn.
- **Your decision:** this amends ADR-0068 §5 and needs an ADR.

**Recommendation:** freeze that perimeter today. Ship in two weeks "a pinned four-role line, GitHub and local, with its first held-out scores", whatever the scores are.

## 4. A real repository

**DomoticsCore: enough stock, not held out**
- **Issues:** 73 ever, 59 of them opened in October by you (I read that as an audit batch), 4 by you in November. 29 are open, 24 of them real.
- **Pull requests:** 26 open: 10 tester Drafts and 14 ready line pull requests. Of the 14, 6 are green and wait only for your label, 3 are green but behind, 4 failed workline's verdict, 1 has red CI.
- **The limit is your label and those verdicts, not supply.**
- **Its issues share one author and one batch**, so they prove little about the product owner.

**TraceGlass and the rest**
- TraceGlass: 10 issues ever, 3 real open. Not enough.
- Your other public repositories: none of the ten I counted has an issue.

**Outside: Unciv** (`yairm210/Unciv`, which you already fork)
- Kotlin, 11.7k stars. In 30 days: 51 issues opened, 30 closed with a linked pull request; 127 since June.
- **Use it as a replay:** fork at the fix's parent, copy the issue, run the line, compare with upstream's merged fix. Nothing is sent upstream.
- **Unsure:** it is a 1.5 GB repository; build time is unmeasured, I did not sample the 30 issues for headless testability, and I did not check for a `kotlin-gradle` pack.
- `esphome/esphome` (63 such issues in 30 days, DomoticsCore's stack) is the heavier alternative.

**Recommendation:** DomoticsCore live, with a daily label pass to finish the roughly 17 issues in flight, plus 20 Unciv issues replayed. About 24 chains give a rate to roughly ±16 points: enough to tell 5 from 8, not 7 from 8.

Sources: [Agent Skills specification](https://agentskills.io/specification), [client guide](https://agentskills.io/client-implementation/adding-skills-support), [Claude Code skills](https://code.claude.com/docs/en/skills.md), [Claude Code headless](https://code.claude.com/docs/en/headless.md), [Codex skills](https://developers.openai.com/codex/skills), [Gemini CLI skills](https://geminicli.com/docs/cli/skills/), [Copilot agent skills](https://docs.github.com/en/copilot/concepts/agents/about-agent-skills), [VS Code skills reference](https://code.visualstudio.com/docs/agents/reference/agent-skills-reference).

Repository paths are relative to the repository's root, read at `origin/main`.

---

Previous: [Synthesis under the maintainer's constraints](04-synthesis-under-constraints.md) · [Index](../course-to-v1-2026-12.md) · Next: [The engine's module map](06-engine-module-map.md)
