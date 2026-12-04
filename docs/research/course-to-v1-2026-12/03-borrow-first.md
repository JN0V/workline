# Borrow first: what the ecosystem ships

Part 3 of 10 of [the course to V1](../course-to-v1-2026-12.md), kept whole as written on 2026-12-04.
What the ecosystem now offers for each block of workline, before anything is rebuilt.

**Verdict: the direction is right, and the part it proposes to shrink is the part the ecosystem now ships.** Orchestration, scheduling and the merge queue are reinvention; the checks that run with no AI, the tester's red-first proof and the solo-maintainer acceptance are not.

## Conclusions

- **The orchestration verdict is out of date.** `docs/research/landscape.md` (2026-09-23) said "building our engine is justified". Since then GitHub Agentic Workflows went GA (2026-10-28), Copilot Agent Merge reached pull requests (2026-10-28) and Claude Ship launched (2026-11-23).
- **The no-orchestrator shape was already known and not borrowed.** `landscape.md` lists addyosmani/factory as "no orchestrator service; issue labels are the queue".
- **Three things stay workline's own**: checks that block with no AI, locally and in CI; a tester apart from the builder with the red-first check; one maintainer's traced yes on a `main` nobody bypasses.
- **It is worth a small project, not a 127k-line engine** — my judgement, not a measurement.

## What the project's research already decided

- **Compared against**: about 40 factories and harnesses (`landscape.md`), issue-to-PR agents (`issue-to-pull-request.md`), controllers and workflow engines (`line-liveness.md`), and self-improving systems (`self-evaluation.md`).
- **Borrowed**: propose/apply from gh-aw's safe outputs and the Linux Foundation triage; faceted prompts from takt; "read the forge's own merge state"; the Agent Skills format.
- **Rejected**: gh-aw as "GitHub only"; BMAD as "local only, LLM drives the flow".
- **Principle 13 broken once, knowingly**: [ADR-0075](../../adr/0075-urgent-work-first-and-a-merge-queue-of-our-own.md) builds a queue because a user's repository has none; `merge-conflicts.md` dropped "move to an organisation" over the Go module path.

## Block by block

| Block | Mature elsewhere | Verdict |
|---|---|---|
| Role prompts | Agent Skills and custom agents as the format; BMAD (56k stars), spec-kit (154k), OpenSpec (76k) as methods; [Claude Code Review](https://code.claude.com/docs/en/claude-ship.md) is GA | Borrow the format; keep the words and the held-out measures (`diagnosing-*.md`) |
| Independent roles | Platforms enforce it: PR Steward "can't approve or merge"; factory's "the writer never grades the work" | Borrow the runner; keep the separation rule |
| Guards | gitleaks, forge rulesets, SARIF; [Claude Approvals](https://code.claude.com/docs/en/approvals.md) is a policy file plus a required check, close to `workline/accepted` | Keep: Approvals is beta, Team/Enterprise, GitHub and Claude only |
| Red-first proof | [tdd-guard](https://github.com/nizos/tdd-guard) (2.4k stars) is session hooks for Claude only; factory's verifier reverts the fix; PatchProof is alpha | Build: nothing mature at forge level, with no agent, tied to acceptance scenarios |
| Propose/apply | [gh-aw](https://github.blog/changelog/2026-10-27-github-agentic-workflows-generally-available) is GA on Free, Team and Enterprise: read-only agent, firewall, threat scan, Claude Code as an engine | Borrow on GitHub; keep a thin own path for GitLab and local |
| Orchestration, scheduling | gh-aw [safe outputs](https://github.github.com/gh-aw/reference/safe-outputs/) (`add-labels`, `dispatch-workflow`), label and schedule triggers; Copilot Automations; Claude cloud routines; [factory](https://github.com/addyosmani/factory): "There is no background factory process" | Borrow: this is the reinvention |
| Merge queue | GitHub's needs an organisation (public repos qualify); Mergify and Trunk advertise free tiers for open source; GitLab merge trains | Borrow, or no queue: strict off plus auto-merge is enough for one maintainer |
| Learning loop | [Warp's loop](https://www.warp.dev/blog/engineering-self-improving-software-factories) (failures in, a reviewed diff to skills out); factory's monthly `/factory-tune`; blameless postmortems; DORA's rework rate | Extend: copy the shape as a prompt-first role; keep the evaluator out of its reach |

## What a borrow-first workline looks like

- **One binary of checks**: committer, gates, `workline test check --base`, bounds, the conformance suite. It runs in a hook and in CI, with no model.
- **A pack of role files**: prompts and their evaluation cases, run by whatever runner the project has (gh-aw, claude-code-action, a local CLI).
- **Thin workflow templates**: labels as the queue, one handoff comment, the forge's events and auto-merge; no states, no tick, no per-issue records.
- **The acceptance model**: an empty bypass list, a label as the person's yes, traced.
- **One thing still to solve**: GitHub's `schedule` is best effort (`reliable-schedule.md` saw 4 to 6 runs a day for an hourly job). A level-based pass still needs a clock, either the existing self-dispatch chain or an outside scheduler.

Is it worth a project?

- **As a product, weakly.** Vendors now cover review, fixing, approval and issue-to-PR. The label-driven factories I found are small or stale: factory has 422 stars and no push since 2026-08-21; busybees and two others have 0 to 2 stars.
- **As one maintainer's guarded line, yes.** Claude Ship is Team/Enterprise only, Copilot Automations cover private and internal repositories only, and the native queue needs an organisation. Nobody else combines checks with no AI, GitLab, and a tester apart from the builder.

## Where I am unsure

- **Merge queue availability**: taken from a search summary of GitHub's docs and from `docs/github/merge-queue.md`; I could not fetch the exact sentence, and found no 2026 change.
- **gh-aw on personal accounts**: the changelog says "GitHub Free", never "personal account". Its `merge-pull-request` output is experimental, and its homepage still said preview.
- **Mergify and Trunk pricing**: read from search summaries, Trunk's only through a third-party review; neither confirmed for a user's repository.
- **Warp's results** are the vendor's own, with no before/after measure.
- **PatchProof** was seen through a mirror only.
- **DORA**: no 2026 report found; the 2025 one is the latest.
- **Not re-read**: Devin, SWE-agent, OpenHands and Renovate; I relied on the October cards.
- **Stars** are the GitHub API's on 2026-12-04.

---

Previous: [Adversarial critique of the judgement](02-adversarial-critique.md) · [Index](../course-to-v1-2026-12.md) · Next: [Synthesis under the maintainer's constraints](04-synthesis-under-constraints.md)
