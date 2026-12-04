# Adversarial critique of the judgement

Part 2 of 10 of [the course to V1](../course-to-v1-2026-12.md), kept whole as written on 2026-12-04.
A second run checks every claim of [the judgement](01-independent-judgement.md) against the repository and the forge.

**Verdict:** the analysis mostly quotes its numbers correctly, but several are stale or retracted in the repository itself. Its central move (shrink the orchestration, use the forge's queue and scheduling) contradicts measurements in the ADRs it cites. The recommendation survives in part.

## 1. Claims

**Hold** (checked at `147bf70ee` and with `gh`):
- 126.6k non-test Go, about 1.4k prompt lines, 77 ADRs, 126 releases (10-01 to 12-03), 0 stars and forks.
- [#1474](https://github.com/JN0V/workline/issues/1474): 50 product-owner runs, 22.3k–32.0k each.
- `states.go` at 40 fixes per KLOC; `internal/forge` at 13.5k lines.
- "Part of": I count 64 of 94 developer PRs since 11-29.
- Blocked: 56 of 142 open issues today.

**Wrong or misleading:**
- **3/3 vs 0/3 is retracted.** `docs/research/diagnosing-a-role-findings.md` lists it as a pitfall: 2 calls, one PR, one leading prompt. On the full set, reading recovers 6 of 34 points.
- **"80% mechanics, so shrink" reverses its source.** ADR-0077 §1 concludes that mechanics stay in engine code, tested on error branches. The net ≤ 0 code budget of 11-25 was withdrawn on 11-28 for harm.
- **Principle 13 is not broken by the own queue.** ADR-0075 leaves a native queue alone where one exists. All three repositories are user-owned, where GitHub offers none.
- **"18 ADR changes"** is 12 ADR changes, 5 rule codes and 1 setting.
- **"No role at 8/10"** dates from 11-25, with five roles scored 4–6; the committer is out of beta. I found no re-score since the fixes.
- **Stale costs.** 64.8M tokens, 92 min and "<0.3%" are from 10-21, when sessions built. 273k is from 11-05, on 5 bugs.
- **Current cost.** Line records of 53 issues closed since 11-27 give a median of 317k fresh tokens per bug (33) and 696k per enhancement (19). This is a floor, since counts restart after a block; the reviewer takes 40%.
- **392 bypasses** ended on 11-14; `main`'s bypass list is empty today.
- **`states.go` is no longer the hot spot.** Fixes since 11-20: `roles/developer/code/review.go` 12, `developer.go` 11, `engine.go` 9, `states.go` 7.

**Not checked:** 11 of 15 send-backs (the maintainer's figure in [#2679](https://github.com/JN0V/workline/issues/2679)), and the 80% classing itself (titles, one reader).

## 2. What it missed

- **The trend.** The line's developer merged 78 of 134 PRs on `main` last week, against 44 of 168 the week before. Fix commits fell from 47% to 35%.
- **"Part of" is partly an honesty fix.** It rose from 30% to 68% after the engine stopped writing `Closes` over a gap the agent had said.
- **DomoticsCore already runs, and stalled.** 28 developer PRs merged 11-20 to 11-26, none since, 11 open. The 13 merges since are pin bumps, one per release. A round on PR [304](https://github.com/JN0V/DomoticsCore/issues/304) reruns hourly on a PR untouched since 11-25. I did not confirm the cause; the open PRs look held by the person's yes and red checks.
- **No outside "Part of" figure exists yet.** 40 of 41 DomoticsCore developer PRs say `Closes`, but most predate the change.
- **Forge scheduling was measured.** Crons fired in 1–12% of slots. Event-driven starts were dropped after `develop #2342` ran 64 times in 2 h 28.
- **A scope cut.** The documentalist, auditor and inspector (about 19k lines) are outside the 1.0 chain by ADR-0052.
- **GitLab.** Principle 10 is called a cost, but the tick is not built there yet.

## 3. Does the recommendation survive?

In part.
- **Keep:** the guards, measuring outside, 1.0 for one maintainer.
- **Drop:** "use the forge's scheduling" and "freeze then shrink"; both were tried and failed on measurement.
- **No-op:** "let agents read" is already ADR-0077 §4.

What I would change:
- **Cut scope, not mechanism:** 1.0 is the chain only; the three roles outside it take bug fixes alone.
- **Decide the queue explicitly:** a native queue needs the repositories in an organisation. The own queue is about 100 lines, so little is gained either way.
- **Release weekly,** to end the pin churn downstream.
- **Freeze new states, markers and settings** (ADR-0077 §5), and test error branches in today's hot files.

Against the alternatives:
- **Continue as is:** the trend improves, but 34 developer PRs, 51 tester Drafts and 56 blocked issues are piled up.
- **Skills-and-prompts rebuild:** measured 0 of 3 at 1.6–4 times the tokens; one clause moved a case from 6/6 to 0/6.
- **Sharper cut:** the scope cut above is the version I would take.

## 4. Three risks, and early signs

1. **Replacing tested mechanics reopens closed classes.** Watch hours with Ready non-empty and nothing running, runs per merged PR, and `pending.txt` growing past its 1 line.
2. **The outside measure starves on the person.** In week 1, watch for fewer than 10 line PRs merged on DomoticsCore, a median over 24 h from green to label, or pin PRs outnumbering line merges.
3. **The 1.0 date slips because a freeze does not move role scores.** The measured levers were model and instruction. Re-score held-out by week 2: no role at 7 or more means the date is not credible. No outside repository recruited by week 1 means the 4-week clock never starts.

---

Previous: [Independent judgement on workline](01-independent-judgement.md) · [Index](../course-to-v1-2026-12.md) · Next: [Borrow first: what the ecosystem ships](03-borrow-first.md)
