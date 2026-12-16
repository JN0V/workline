# The Freehand paper (arXiv 2612.02442) and workline (2026-12-08)

**Question.** "Freehand: The Bitter Lesson Comes to Agent Harnesses"
([arXiv 2612.02442](https://arxiv.org/abs/2612.02442)) says a bare harness
now beats rule-heavy ones on frontier models: what does that change for
[ADR-0078](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md)'s course to V1?

Read 2026-12-08: the whole PDF (31 pages, v1 of 2026-12-01) and the abstract page. workline read at `origin/main`
(`1310a105b`). **[P]** = the paper's claim. **[I]** = an inference for workline, not measured.

## Decisions (the maintainer, in session, 2026-12-08)

- **Re-measure two unbridled arms on `claude:opus`**: the product owner
  with fewer engine rules ([#2804](https://github.com/JN0V/workline/pull/2804))
  and the tester's arm ([#2758](https://github.com/JN0V/workline/pull/2758)),
  3 runs each, same points, before either is closed (item 1).
- **Arms are reported as paired per-case differences**: the difference
  per case, wins, ties and losses, a sign-flip p and a bootstrap
  interval, beside the mean and sd (item 2). Done for the arms measured
  so far: [phase 2 measures, "Arms read case by case"](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/phase2-measures-2026-12.md#arms-read-case-by-case).
- **Then a short-prompt product owner arm on Opus**, against the current
  prompt on Opus (item 3).
- **Freehand as the developer's harness, after V1**, through `cmd:`
  (item 5).
- **Spare the subscription**: the owner's caution. Each arm is one
  measure of 3 runs; nothing is run twice that a re-read of kept rows
  answers.

## Pour le mainteneur

Ce papier (Microsoft Research, prépublication du 1er décembre, non relue par des pairs) mesure qu'avec les modèles de pointe (Opus 5.5, GPT-6-astra), un agent à qui on donne seulement un shell, sa mémoire et un compteur de coût fait mieux (+5,1 points en moyenne) et deux fois moins cher que Claude Code, Codex ou Gemini CLI avec leurs règles et leurs outils. Mais avec les modèles d'un cran en dessous (Sonnet 5.5), c'est l'inverse : le cadre rigide gagne de 6,7 points. Pour workline, cela confirme la direction de l'[ADR-0078](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md) (débrider les rôles, le moteur ne dit que des faits, les garde-fous restent dans le moteur et la forge), avec une réserve importante : trois de nos quatre rôles V1 tournent sur Sonnet, là où le papier dit que les règles aident encore. L'essai le plus rentable est donc de mesurer les bras « débridés » sur Opus avant de conclure qu'ils échouent, en commençant par le product owner. Le papier ne dit rien sur les juges LLM, la revue de code, les rôles multiples ni les tâches « issue vers pull request » : il ne justifie ni de supprimer nos garde-fous, ni de changer d'agent avant V1.

## The paper in 10 lines

- **Question [P]**: do the decisions a harness fixes in advance (workflow prompts, tool suites and timeouts, threshold compaction) now cost frontier models more than they save?
- **Method [P]**: Freehand = a ~200-word descriptive prompt, one `bash(command, timeout_s?)` tool, the transcript as a file the model edits, a one-line footer (turn, context, tokens, cost, time). No rules, no reminders.
- **Data [P]**: 5 benchmarks with official verifiers (Terminal-Bench 4: 63 tasks, TB-Science 70, Agents' Last Exam 105, OSWorld 2.1 108, AutomationBench 600), 2 to 5 rounds, 191 rounds; GPT-6-astra, Claude Opus 5.5, Gemini 4 Carbon (TB4 only), high effort.
- **Baselines [P]**: Codex, Claude Code, Gemini CLI, OpenCode, Pi, DeepSeek Harness, mini-swe-agent, pinned versions, same containers.
- **Main result [P]**: higher score and lower cost in 11 of 11 settings against the first-party harness: +5.1 pp (95% CI +3.3 to +7.0), cost −49% ($3.73 against $7.34 a task), input tokens −44% to −91%.
- **Against Claude Code on Opus 5.5 [P]**: +7.0 pp TB4 (p = 0.06), +1.0 TB-Science (p = 0.89), +4.2 ALE, +5.2 OSWorld, +6.5 AutomationBench; cost 0.28 to 0.70 times.
- **Ablations [P]** (GPT-6-astra only): Codex's prompt and tools put back: −3.8 pp on ALE (p = 0.016), −2.5 pp on TB4 (p = 0.43), cost +53% to +68%. Self-managed context replaced by 90% compaction: same score, cost +7% to +19%.
- **Reversal [P]**: on lower-tier models (TB4, 5 rounds) the first-party harness wins: Claude Code +6.7 pp on Sonnet 5.5 (p = 0.024), Codex +5.7 pp on GPT-6 Sol (p = 0.057), DeepSeek Harness +5.1 pp on V4.1 Flash. Claude family interaction +13.7 pp (p < 0.001).
- **Mechanisms [P]**: scripts instead of chained tool calls; waiting instead of polling (a fixed 30 s timeout: 334 polls, $70.77 against $2.28); Claude Code injects 38 to 199 reminders a task; a heavy prompt alone caused a false refusal 10 of 10 times on one benign task, and a halt to ask the user for a file that was public.
- **Limits**: no limitations section. Mine below.

## How much to trust it

- **Venue**: arXiv preprint, one week old, not peer reviewed. The authors evaluate their own harness. Code announced at `github.com/microsoft/FreeHand`; I did not open it.
- **For it**: 946 tasks, task-level paired permutation tests, Holm correction, leave-one-benchmark-out, a result against itself reported (lower-tier models), baseline costs under-counted, which is conservative.
- **Aggregate strong, single settings weak [P]**: 4 of 11 first-party comparisons survive Holm; with 63 to 70 binary tasks the CI half-width is 7 to 9 pp. Do not quote one setting alone.
- **The ablation confounds prompt and tools**, and runs on GPT-6-astra only. "Prompt alone hurts" rests on one task (zdock).
- **The reversal rests on one benchmark** (63 tasks); the GPT family is at p = 0.053; no lower-tier Gemini pair.
- **Baselines at defaults**, versions differing by benchmark (Claude Code 2.1.170 on OSWorld, 2.1.299 elsewhere). Case studies are chosen single runs.
- **Speed**: after a post-hoc normalization; against first-party not significant (p = 0.38); the lockstep rerun has 44 tasks. Ignore "faster".
- **External validity for workline [I]**: tasks are terminal, science, GUI and workflow, scored by a verifier. None is an issue taken to a pull request, a review, a spec or a test written from scenarios. Scores stay at 50 to 80%.

## Impacts on workline, ranked by expected value for V1

1. **Try each failed "unbridled" arm on Opus before closing it.** Measure.
   - [P] Fewer presets help frontier models and hurt the tier below, in the Claude family too.
   - Fact: [`internal/agent/claude.go`](../../internal/runner/agent/claude.go) maps `standard` to Sonnet; product owner, tester and reviewer are `tier: standard`, only the developer is `frontier`.
   - Fact: the product owner's read-the-repository arm ([#2759](https://github.com/JN0V/workline/pull/2759)) scored 3.56 against 4.48 at 2.2 times the tokens, on Sonnet ([phase 2 measures](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/phase2-measures-2026-12.md#product-owner)).
   - [I] That loss may be the tier, not the structure. [ADR-0078 phase 2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#phase-2-unbridle-the-roles-silence-the-engine) already allows "one variant (a stronger model)": run #2759 and the tester's read arm on `claude:opus`, 3 runs, same points. Bar unchanged (score, clean changes, 2 times fresh tokens).
   - [I] Contradicts nothing decided; it changes the order: model first, then rules.
2. **Report arms as paired per-case differences.** Measure change, no new run.
   - [P] The task is the unit, not task × round; pooling runs inflates the sample; pair by task, bootstrap over tasks then rounds.
   - Fact: phase 2 reports mean and sd over 3 runs on 15 to 17 cases.
   - [I] Add to the replay report: per-case difference arm − baseline, sign-flip p, bootstrap CI, wins/ties/losses. It supports the "under 1 point, read by hand" rule of [ADR-0078's amendment](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-07-g1-passes-on-the-scorers-known-error) and tells how sure +1.83 (soft reader) or +1.22 (#2791) are.
3. **Shorten the product owner's instruction, on Opus, as one arm.**
   - Fact: [`roles/product-owner/prompts/instruction.md`](../../roles/product-owner/prompts/instruction.md) is 4,675 words; developer 508, reviewer 404, tester 1,205.
   - [P] Multi-thousand-word prompts cost score on frontier models and caused over-reliance on the user.
   - [I] wl-1773 ([#2797](https://github.com/JN0V/workline/issues/2797) asks the reporter what the code holds) looks like that failure. Arm: a descriptive prompt of about 500 words (what the engine does with the answer, what a person reads) on Opus against the current one on Opus. Not on Sonnet: the paper predicts a loss there.
4. **A meter instead of silent caps for the developer and the tester.** Measure first.
   - [P] Total budgets stay with the host; fixed per-step limits and budget reminders hurt; telling the model what it has spent, with no instruction, helped.
   - Fact: [`roles/developer/role.yaml`](../../roles/developer/role.yaml) caps 500k tokens, 300 turns, 3,600 s, `proof-seconds: 900`; tester 40 turns, 25 min.
   - [I] First count, in existing held-out logs, runs ended by a cap or by Claude Code's command timeout, and polling turns. Only if that is a visible miss class: state the caps and the spend as facts in the task (fits [ADR-0078 §2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)). No new setting ([§12](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#12-the-principles-for-this-period)).
5. **Freehand as the developer's harness through `cmd:`, after V1.**
   - [P] Opus 5.5 under Freehand beats Opus 5.5 under Claude Code at 0.3 to 0.7 times the cost.
   - Fact: the developer runs Claude Code with its own prompt kept (`--append-system-prompt-file`), the paper's baseline; [ADR-0078 §11](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#11-the-cmd-agent-kept-as-a-seam-and-a-test-hook) keeps `cmd:` for one held-out pass after V1.
   - [I] Make that pass Freehand on Opus, in the worktree sandbox, bounds unchanged: it isolates the harness from the model. Expect tokens to move more than score: the developer audit says its held-out points are craft points ([the developer audit](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/developer.md#summary), item 4).

### What it confirms

- **[ADR-0078 §2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)** (the engine states facts, never a judgement in a role's name) and the 2026-12-07 guidance (flexible first): same direction as "a meter, not rules" [P], for frontier models only.
- **[ADR-0078 §2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only) token rule** (simpler wins up to 2 times the tokens): [P] the simpler harness was also cheaper. workline's soft reader shows the same shape: +1.83 at 0.33 times the fresh tokens (fact; its `role.yaml` says `standard`, the run's model is not on the measures page).
- **[Principle 6](../PRINCIPLES.md) and the guards** (propose/apply, bounds, frozen tests, no token): [P] "permissions, sandboxing and total budgets limit what an agent may do, not how"; boundaries belong to the environment, not to prompt rules.
- **[ADR-0077](../adr/0077-each-decision-where-it-can-be-proven.md)** (mechanics in tested code, judgement in the prompt): compatible; the paper removes prescriptions on how to solve, not checks on facts.
- **[The hard-rules audit](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/README.md)**: [I] its LOOSEN verdicts on form (refusing an answer for six whys, a try by its opening keyword) are presets in the paper's sense.

### What it contradicts or qualifies

- **"Unbridle" as one policy for all roles**: [P] the sign depends on the model tier. [I] On Sonnet roles, removing structure can lose points; a rule is loosened per role and per model, on a measure.
- **[Principle 3](../PRINCIPLES.md) reversed with read-only tools** ([ADR-0078 §12](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#12-the-principles-for-this-period)): [P] the gain came from a general shell, not from more read tools; dedicated read tools loaded whole files that every later call paid for. [I] Read, Glob and Grep may give less than hoped and cost tokens; workline's own [#2759](https://github.com/JN0V/workline/pull/2759) result agrees. This is no case for a shell in read-only roles (below).

### What we should not do

- **Not delete guards or caps on the paper's word**: it keeps them, in the host.
- **Not give a shell to the product owner, the reviewer or the tester's reader**: the paper runs in throwaway containers; these roles read hostile text with no sandbox of their own ([ADR-0078, Consequences](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#consequences)).
- **Not swap Claude Code before V1**: [ADR-0078 §6](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#6-the-line-stops-working-on-workline-until-v1) and [§12](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#12-the-principles-for-this-period) refuse scope growth and new settings; no benchmark here resembles workline's tasks.
- **Not reopen "a rebuild on skills and prompts"** ([ADR-0078, Not chosen](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#not-chosen)): the paper moves no mechanics into prompts; workline measured that move at 0 of 3.
- **Not strip prompts on Sonnet-tier roles** to save tokens: [P] on Sonnet 5.5 the minimal harness lost 6.7 pp at equal cost.
- **Not adopt context self-editing**: [P] same score, 7 to 19% cheaper, on runs of 50 to 110 turns; [I] workline's role calls are far shorter, the developer excepted.

## What it says on the topics asked

- **LLM-as-judge**: nothing. All scores come from official verifiers.
- **Evaluation**: paired task-level tests, the task as unit, Holm, equivalence by TOST at ±3 pp, leave-one-out; small binary sets cannot resolve 2 to 6 pp (item 2).
- **Multi-agent roles**: not tested. Sub-agent orchestration is set apart as an axis not studied (appendix A, "A5") and left as future work. [P, weak] the harness with 7 sub-agent tools was the costliest ($12.76 against $3.23). It cites others' work that orchestrators and agent teams bring little; it does not measure it.
- **Rules vs judgement**: the core claim, bounded to how a task is solved and to frontier models.
- **Review and testing agents**: nothing measured; verification middleware is only cited as related work.
- **Token cost**: static prefix 5.2k to 15.1k tokens against 0.35k; input tokens −44% to −91%; cost −49%. [I] workline's role prompts are small beside Claude Code's own prefix, which only the developer's call keeps.
