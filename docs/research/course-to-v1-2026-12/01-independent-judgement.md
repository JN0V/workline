# Independent judgement on workline

Part 1 of 10 of [the course to V1](../course-to-v1-2026-12.md), kept whole as written on 2026-12-04.
The first, independent look: can workline reach its goal, against a skills-and-prompts build, and which principles hold.

**Independent judgement on workline (read at `origin/main` 147bf70ee, 2026-12-04)**

## Conclusions

1. **The goal is reachable as a personal line, not yet as a product.** A real "1.0" is plausible in 2–6 weeks. A line that other people can adopt and that does not eat its own output is 3–6 months away, and only if the mechanics shrink.
2. **A skills-and-prompts build would be far cheaper to maintain, but would lose the parts that work best.** The project's own measurements do not support "more prompts means better results".
3. **Both principles are right only in part**, and the project has already said so in its own ADRs.
4. **Change course; do not restart.** Keep the guards and proofs, freeze and shrink the orchestration.

## 1. Can it reach its goal?

The goal in the first README was a "software factory": one job per role, tools for mechanical work, AI only for judgement, and "everything keeps working without AI".

**What works**
- The chain exists. V1 was accepted on 2026-11-11, with 9 of 9 issues merged on Kotlin, C++ and Python copies (ADR-0052, [#1266](https://github.com/JN0V/workline/issues/1266)).
- The developer role now carries real load: 246 of its pull requests merged, 51–72 a week since W47, median 1.7 hours open.
- It runs on a second repository: 45 App pull requests merged on DomoticsCore.

**What does not**
- **It mostly builds itself.** About 80% of bug issues are the line's own mechanics, and rising (ADR-0077). The recent open issues are almost all about queue, tick, quota, markers and blocks.
- **Quality is below its own bar.** No role reaches the maintainer's 8 of 10: reviewer 5, product owner 5, documentalist 4 (ADR-0074). Every role but the committer is still beta.
- **Much output is partial or returned.** 42 of 61 developer pull requests said "Part of", not "Closes"; 11 of 15 feature pull requests were sent back; 57 of 150 open issues were blocked ([#2679](https://github.com/JN0V/workline/issues/2679)).
- **The backlog grows.** 80–108 issues a week are opened by the person's account against 53–64 closed; 142 are open.
- **The mechanism is heavy.** About 127k lines of non-test Go against about 1.3k lines of prompts, 77 ADRs, 126 releases in 10 weeks. The last 1,000 workflow runs span only 11 hours.
- **Loops burn tokens.** On [#1474](https://github.com/JN0V/workline/issues/1474) the product owner ran 50 times at 22–31k tokens each on one issue before a 1.6M backstop stopped it.
- **Nobody else uses it.** 0 stars, 0 forks, 1 outside commit.

**Cost, by its own measures**
- 64.8M tokens (cache reads included) and 92 minutes per product pull request when built by sessions (ADR-0051).
- About 273k fresh tokens per small merged bug when built by the line's developer (ADR-0063).

I am unsure of total spend; no document sums it.

## 2. Against a skills-and-prompts build

**Better**
- Perhaps a tenth of the code, and far fewer mechanics bugs. Fixes cluster in the state files: `internal/line/states.go` has 40 fix commits per thousand lines against a mean of 7.
- Faster to change, and it follows model improvements for free.
- One measured case favours it: an agent reading the repository found 3 of 3 defects where the engine-cut input found 0 of 3 (ADR-0074).

**Worse**
- The project's own bench says replacing code with agent reading won 0 of 3 tries: equal quality at 1.6 to 4 times the tokens (ADR-0077).
- Less reproducible, and harder to prove a defect stays fixed.

**Lost**
- The propose/apply split (the agent holds no write token), the empty bypass list on `main`, the red-first test proof, gates on tool output, and about 2,500 conformance cases.
- The lesson of ADR-0068: sessions bypassed `main`'s ruleset 392 times in a month. Prose rules did not hold; a forge guard did.

The two pieces of evidence conflict, and the bench cases were written for the current design, so the 0 of 3 result may be biased.

## 3. The principles

- **"As much as possible in code, to save tokens": wrong as stated.**
  - The line's own agents cost under 0.3% of a build's tokens (catch-and-cost.md); 79% is the build run. Code that prepared input saved little and created the bug surface.
  - The right version is already written: code only what converges, and move a part only on a failing case (ADR-0065, ADR-0077 §4).
  - The remaining error is Go that makes judgement calls, such as an issue's kind read from its first 600 characters.
- **"Works with no AI": right for checks, wrong for roles.**
  - Committer, gates, red-first check and bounds must run and block with no agent. That is the durable asset.
  - Forcing roles to work with agent `none` turned judgement into regexes (ADR-0066), which already relaxed it. Make that relaxation permanent.
- **Help:** 6 (the forge's guards decide), 12 (fail loud), 7 as reworded (a case, not a new rule code), 13 (borrow).
- **Hurt, as practised:**
  - 14 (automatic everywhere) drove the tick, wake and queue machinery.
  - 10 (same everywhere) multiplies the forge code: `internal/forge` is 13k lines.
  - 13 is broken by the home-grown merge queue (ADR-0075).
  - "Write it down" has made the contract itself a load: 18 ADR changes in 7 days on the drift issue.

## 4. Recommendation: change course

- **Keep:** committer, gates, propose/apply, red-first proof, bounds, the conformance suite, the role prompts, the forge guards.
- **Freeze, then shrink the orchestration:** states, tick, wake, own merge queue, per-issue records. Use the forge's own queue and scheduling.
- **Let agents read the repository** inside the existing sandbox. Delete input-preparing code only where a held-out case shows no loss.
- **Stop self-hosting as the main proof.** Point the line at DomoticsCore and one outside repository for four weeks. Count "Closes" share, send-backs and tokens per merged issue there.
- **Ship 1.0 as what it is:** a guarded line for one maintainer.

Restarting would throw away the measured guards and repeat the same learning.

---

[Index](../course-to-v1-2026-12.md) · Next: [Adversarial critique of the judgement](02-adversarial-critique.md)
