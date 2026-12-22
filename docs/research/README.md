# Research

What already exists, so we build only what is missing. Findings as of 2026-09-23;
stars and dates were checked against the GitHub API that day.

## Cards

### Panoramas

| Card | Question it answers |
|---|---|
| [landscape.md](landscape.md) | Who already does role-based or "software factory" development, and what to take from them |
| [portability.md](portability.md) | How to define a role once and run it on any coding agent |
| [server-side.md](server-side.md) | How to run roles in GitHub Actions, GitLab CI or on a server, safely |
| [docs-and-release.md](docs-and-release.md) | Tools for the committer, release manager and documentalist |
| [gates.md](gates.md) | Tools for review, architecture, security, performance and test integrity |
| [model-selection.md](model-selection.md) | How to pick a model per role without naming one |
| [install-and-adoption.md](install-and-adoption.md) | How other CLIs diagnose a machine, set it up and adopt a repository |
| [push-approval.md](push-approval.md) | How a git hook asks a person with no terminal: an editor's button, an agent's shell |
| [ci-and-forge.md](ci-and-forge.md) | The documentalist in CI on GitHub (models, protected main, a bot's commits, forks, conversations to resolve); a bot writing GitLab issues |
| [roles-panorama.md](roles-panorama.md) | Which roles a line needs for any project, which are gates, SonarQube read not rerun, and the order to build them |

### Focused

| Card | Question it answers |
|---|---|
| [documentalist.md](documentalist.md) | How to keep docs true, short and linked to product docs |
| [release-manager.md](release-manager.md) | Release PR vs tag vs direct, where versions live, what stays human |
| [product-owner.md](product-owner.md) | What forges, bots and AI triage tools do for a backlog, and what a product owner adds |
| [surfacing-proposals.md](surfacing-proposals.md) | Where backlog bots show proposals, how a person says yes, no or "change this", what forges record |
| [issue-formats.md](issue-formats.md) | Where forges keep an issue format, the names of its sections, a bug with no reproduction, an issue's kind |
| [priority-and-weight.md](priority-and-weight.md) | Where forges keep an issue's priority and effort, the scales in use, who estimates |
| [self-evaluation.md](self-evaluation.md) | How automation and agents are judged in production, and how self-improving systems keep people in control |
| [code-review.md](code-review.md) | How AI code reviewers find, verify and post findings; what reviews a spec before it is built |
| [single-reader-review.md](single-reader-review.md) | What one adversarial reader of a whole change asks and how it grounds a finding; what the reviewer's single reader borrows |
| [code-navigation.md](code-navigation.md) | How tools find a function's bounds, callers and callees with no build, in any language |
| [code-outline.md](code-outline.md) | How tools give a file's declarations without bodies and follow its imports, with no parser per language |
| [judge-reads-code.md](judge-reads-code.md) | How judges and reviewers get the code beyond a fixed context — the model reading, its caps, its cost |
| [auditing-agent-acts.md](auditing-agent-acts.md) | How automated decisions are sampled, re-read by another reader, disputes settled, an error rate reported |
| [merge-conflicts.md](merge-conflicts.md) | Why open pull requests conflict with `main`, what forges and git offer, what workline adds |
| [merging.md](merging.md) | What a person does at merge, who merges elsewhere and how autonomy is graded, whether merging is a role |
| [issue-to-pull-request.md](issue-to-pull-request.md) | How coding agents take an issue to a pull request: trigger, rights, scope, proof, review rounds, caps, rejections |
| [agent-sandbox.md](agent-sandbox.md) | How a coding agent works on the code — tools, rights, sandbox, in-place edits — and its token cost |
| [inspector.md](inspector.md) | How SARIF, the forges and linters tell a merge request's new findings, where the base's come from, AI triage measured |
| [tests-first-and-corpus.md](tests-first-and-corpus.md) | How tests are written from acceptance criteria first, kept red off `main`, selected per change, cut when useless |
| [acceptance-test-disputes.md](acceptance-test-disputes.md) | How teams settle a builder's objection to an acceptance test: three amigos, example mapping, code owners, contracts |
| [root-cause.md](root-cause.md) | Five whys, its limits and alternatives, and how agent frameworks ship a method as a shared skill |
| [inspector-coverage.md](inspector-coverage.md) | Which linter fits each language, how it is suggested and installed pinned, the licences that limit it, AI in its place |
| [forge-boards.md](forge-boards.md) | What GitHub Projects and GitLab boards move on their own, what an App may write, what agents and trackers do when work starts |
| [person-on-the-loop.md](person-on-the-loop.md) | How questions time out (lazy consensus), an agent writes its assumptions, features ride a release candidate, a bug not reproduced is told |
| [reliable-schedule.md](reliable-schedule.md) | How a periodic job runs on time on GitHub Actions with nothing outside the forge and no runner held |
| [qa-campaigns.md](qa-campaigns.md) | How test campaigns are planned and played on a release candidate: test runs, simulated inputs, hardware-in-the-loop, AI explorers |
| [line-liveness.md](line-liveness.md) | How controllers, workflow engines and supervisors keep every item moving or saying why, retry their own failures, stop loops, and test it |
| [skills.md](skills.md) | Which public skills and directories fit optional know-how, who loads the Agent Skills format, how an agent without it gets one, and what to try first |
| [freehand-paper.md](freehand-paper.md) | What the Freehand paper (a bare harness beats rule-heavy ones on frontier models, loses on the tier below) changes for the roles, and what the maintainer decided |
| [single-reader-review.md](single-reader-review.md) | What the BMAD Method's code review asks as one adversarial reader, and which of its questions and evidence rules the reviewer takes |
| [product-roles-elsewhere.md](product-roles-elsewhere.md) | How the BMAD Method's product roles moved to reading the project themselves, one story a call, and what the product owner takes |
| [test-roles-elsewhere.md](test-roles-elsewhere.md) | How the BMAD Method's test roles turn acceptance criteria into tests, set depth and review them, and what the tester takes |

### Measured

The dated working papers (measures, diagnoses and audits of workline) left the
tree on 2026-12-16; read them, and their index, at
[commit 6048ae72](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/README.md#measured).

| Card | Question it answers |
|---|---|
| [moments.md](moments.md) | How long a developer waits at each moment, the budgets others keep, where a check is skipped |
| [token-costs-measured.md](token-costs-measured.md) | What a call of each role spent in tokens on real repositories, so a cap can be sized |
| [models-measured.md](models-measured.md) | What each model and effort gives per role: score, tokens, time, failures; the living reference |
| [test-roles-elsewhere.md](test-roles-elsewhere.md) | How an agent method's test architect designs, traces and reviews tests, and what the tester takes from it |
| [rounds-v1-tooling.md](rounds-v1-tooling.md) | How the candidate's 3,000 seeds, Round L's four local copies and the scoring of its chains against the maintainer's recorded judgements are run, and what each borrows |

## Method

The first pass searched by product category, in English, and missed projects
with over a thousand stars. What worked on the second pass:

- **Use the ecosystem's words, not ours.** Nobody says "intentions",
  "documentalist" or "model grid". They say *software factory*, *harness
  engineering*, *control plane*, *proposals*, *gates*, *ledger*, *evidence*.
- **Curated lists about harnesses and factories**, read in full:
  varun1505/awesome-software-factories, ai-boost/awesome-harness-engineering,
  walkinglabs/awesome-harness-engineering, bradAGI/awesome-cli-coding-agents,
  hashgraph-online/awesome-codex-plugins, Engineering4AI/awesome-spec-driven-development.
- **Hacker News "Show HN"** through the Algolia API, filtered by date.
- **GitHub topics** (`software-factory`, `agentic-sdlc`, `harness-engineering`,
  `spec-driven-development`) with star ranges, so small repos are not drowned.
- **Package registries**: crates.io and pkg.go.dev surface single-binary tools.
- **Japanese sources** (Zenn, Qiita): several of the best projects have JA READMEs.
- **Describe the mechanism** in a web search ("agent writes proposals,
  deterministic applier, no write token") rather than a category.
- Several agents in parallel, each with its own strategy and a shared list of
  projects already known, so each one only reports new ones.

Dry: Reddit (blocked), Chinese sites (mostly noise), GitHub code search (slow,
loose matching), searches in our own vocabulary.
