# Code or prompt — is "too much code, more prompts" true? (2026-11-28)

**Question.** Non-test Go grew 80% in a month, and a code budget (net ≤
0 lines of non-test Go a fix, 2026-11-25) followed. Do workline's
problems come from too much engine code, and do more prompts and less
code give better results?
[ADR-0077](../adr/0077-each-decision-where-it-can-be-proven.md) is the
decision.

**Verdict: mixed**, by two analysts working apart.

- **Holds**: the code grew fast; fixes follow code volume; mechanics
  bugs cluster in the line's state files and the big orchestrators.
- **Does not hold**: "move work from code to prompts and results
  improve". Replacing code by an agent's reading won 0 of 3 measured
  tries, equal within noise at 1.6 to 4 times the tokens.
- **The measured defect is code in the wrong place**: Go that makes
  judgement calls, beside code missing on error paths (silent stops).
- **The budget** changed the shape of fixes, not the quality seen in
  four days, and showed signs of harm.

Read-only, at `origin/main` `0f5e0bb1b` (1,815 commits). M measured, J
judged by one reader, R taken from an earlier report.

## Growth (M)

Lines of `.go` outside `_test.go` and `tests/`, comments and blanks in,
at the last commit before each date.

| Date | Lines | Per day since previous |
|---|---|---|
| 09-28 | 8.7k | |
| 10-12 | 38.8k | +2.2k |
| 10-26 | 66.6k | +2.0k |
| 11-09 | 100.4k | +2.4k |
| 11-16 | 113.7k | +1.9k |
| 11-20 | 119.0k | +1.3k |
| 11-25 | 120.0k | +0.2k |
| 11-29 | 121.5k | +0.37k |

- **+80% in a month**: 66.6k → 120.0k, 10-26 → 11-25.
- **Growth had stopped on 11-20**, five days before the budget: layout
  moves, features down to one a day. After 11-25: +1.5k (+1.2%).
- **Where, 10-26 → 11-25**: `internal/line` 1.2k → 8.2k,
  `internal/engine` 7.2k → 12.3k, `internal/backlog` +3.8k,
  `internal/forge` +3.6k. Roles today: documentalist 13.9k, tester 9.7k,
  reviewer 8.9k, developer 6.9k.
- **Prompts**: about 1.3k lines in all, against 121k of Go.

## Fix churn (M)

Commits on `main` (one a pull request) whose subject starts with `fix`.

| Period | Commits | fix | fix touching Go | fix touching a prompt |
|---|---|---|---|---|
| to 10-14 | 864 | 14% | 91% | 29% |
| 10-15 → 31 | 260 | 19% | 94% | 4% |
| 11-01 → 12 | 280 | 58% | 93% | 12% |
| 11-13 → 24 | 314 | 40% | 85% | 2% |
| 11-25 → 28 | 97 | 54% | 73% | 21% |

Fix commits per KLOC by package (803 package-fixes on 115k lines, mean
7.0): product owner 17.3, `internal/agent` 16.6, `cmd/workline` 11.6,
`internal/engine` 10.2, developer 9.5, `internal/line` 8.7, tester 7.2,
documentalist 5.8, reviewer 5.1, `internal/backlog` 5.0,
`internal/forge` 4.7, `internal/kit` and `sample` 1.8.

| Fixes | File | Lines today | Per KLOC |
|---|---|---|---|
| 74 | `internal/engine/engine.go` | 4,316 | 17 |
| 50 | `internal/line/states.go` | 1,238 | 40 |
| 50 | `internal/backlog/backlog.go` | 4,108 | 12 |
| 47 | product owner's main file | 2,525 | 19 |
| 41 | `cmd/workline/main.go` | 3,355 | 12 |
| 28 | tester's `write.go` | 1,232 | 23 |
| 28 | `internal/line/record.go` | 772 | 36 |
| 19 | `internal/agent/claude.go` | 712 | 27 |

- **Concentrated in files**: 28 of 364 files hold 50% of fix touches;
  the top 10 hold 30%.
- **Spread across packages**: fixes follow size (Spearman 0.85); density
  does not (−0.08).
- **Hot spots are flow, not input preparation**: the state files (36 to
  40 a KLOC) and the big orchestrators. The reviewer's and
  documentalist's packages, which hold the pickers a removal aimed at,
  are below the mean.

## Failure causes

Classes: (a) code mechanics, (b) code-and-prompt coupling (input cut,
answer parsed), (c) AI judgement or prompt, (d) process or spec, (e)
external.

| Bug issues created | n | a | b | c | d | e |
|---|---|---|---|---|---|---|
| to 11-08 | 123 | 70% | 28% | 2% | 0 | 0 |
| 11-09 → 22 | 145 | 78% | 15% | 5% | 0 | 2% |
| 11-23 → 28 | 57 | 85% | 10% | 0 | 5% | 0 |

- **Bug issues (M count, J class by title, 40 drawn a period)**: about
  80% mechanics, rising; coupling falls 28% → 10%.
- **Owner send-backs** (R, [the developer's
  diagnosis](diagnosing-the-developer.md), 21 cases): craft 38%; the
  engine's `Closes` over a gap the agent had said 29%; round mechanics
  and merge skew 14%; the issue itself 19%.
- **The two sources disagree by construction**: a bug records what the
  engine did wrong, a send-back what a role's work lacked.
- **The 20 latest fix commits** (J, adversarial view, [#2390] back to
  [#2218]): 10 deterministic mechanics, each fixed with tests (+19 to
  +312 test lines); 5 engine code distorting judgement (`Closes`
  hard-coded, a doc never shown, a kind read on 600 characters, refusals
  never re-asked, scenarios named from six words); 4 prompt content; 1
  policy.
- **40 open issues** (J): about 19 mechanics (quota, queue, state
  comments, silent stops, claims), 11 judgement or size, 7 docs.
- **Silent stops are one class** (R, an audit of 11-27): `Call` set at
  one site of about 15 blocks; states dropped when an apply fails; a
  read error taken for a person's commit. The fix is more tested code.
- **"Input starvation"**, ranked first on 11-25, was not confirmed:
  reading recovers 6 of 34 out-of-diff points (R).

## The prompts-over-code bet (R)

From [ADR-0074's
amendment](../adr/0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md#amendment-2026-11-28-step-2-stopped-the-bar-amended)
and [the findings](diagnosing-a-role-findings.md).

| Change | Kind | Result | Tokens |
|---|---|---|---|
| Reviewer reads, pickers deleted ([#2273]) | code → prompt | equal: 14–18 of 28 against 15–17; kept catches lost | +55% |
| Product owner reads ([#2277]) | code → prompt | not shown better than the text alone | ~4× |
| Documentalist reads, parts deleted ([#2276]) | code → prompt | equal within noise | 2.2× |
| Documentalist reads and cites, parts kept ([#2313]) | prompt + code | 17 of 21 against 9, held out, one run | not read |
| Developer on Opus with a checklist ([#2304]) | model + prompt | 16, 16, 15 of 19 against 4; in-sample | 2.5× fresh |
| Product owner, 25 lines of instruction ([#2297]) | prompt | bounds 0/24 → 16–19/30 in-sample; held out 0/6 and 9/12 | flat |
| Tester `mend`, `Part of #n`, wake on request ([#2306], [#2291], [#2220]) | engine code added | deliver-nothing 7 → 1 of 45; 23 wasted rounds gone | flat |
| Dead code removed ([#2272]) | deletion | 122 lines, not the 4.7k estimated | — |

- **Replacing code by reading: 0 wins of 3**, at 1.6 to 4 times the
  tokens.
- **Adding to prompts works where the cause is judgement**, with a
  stronger model; every such gain is in-sample, an upper bound.
- **Three shipped gains are added engine code.**
- **The levers were model and instruction, not the ratio**: an Opus
  verifier scored 24.2 against 17.3 of 34; lenses with or without reads
  were level at equal model.
- **Prompts are fragile**: held-out bound case
  [workline#1599](https://github.com/JN0V/workline/issues/1599) 0/6 with
  every text; one clause moved
  [TraceGlass#8](https://github.com/JN0V/TraceGlass/issues/8) from 6/6
  to 0/6.

## Since the budget, 11-25 → 11-28 (M, no control)

| Measure | 11-13 → 24 | 11-25 → 28 |
|---|---|---|
| Fix commits net ≤ 0 Go | 5% | 41% |
| Median net Go per fix | +22 | +8 |
| Go lines per day | +781 | +367 |
| Prompt lines added | 49 | 326 |
| Developer PRs merged: mean commits | 4.1 | 3.7 |
| Developer PRs closed unmerged | 23% | 17% |
| Session PRs: mean commits | 2.7 | 4.4 |
| Session PRs: median hours to merge | 0.8 | 2.7 |
| Bug issues per day | 9.9 | 7.5 |
| `test` on `main` | not fetched | 97 of 97 green |

- **Quality**: no clear move; what moved is within what Opus and the
  checklist (11-27) explain. Four days is too short.
- **Denser code to hit zero**: 9 of about 30 fixes land at or just under
  net 0 ([#2226] 57/57, [#2230] 53/53, [#2220] 38/38, [#2216] 20/20,
  [#2291] 154/156, [#2222] 57/59, [#2289] 34/36, [#2218] 67/72, [#2306]
  42/48); [#2291] adds lines up to 204 characters. Mean line length 35.6
  → 35.9.
- **Shortcuts and refusals**: [#2306] inlines four copies of a role-name
  check "to go after 1.0"; [#2390]'s developer stopped on "the code
  budget is exceeded … net +40"; two re-slices ([#2337], [#2349]);
  [#2384] at +371 lines for ~200 asked.
- **Logic moved to less-tested places**: four Forgejo fixes in a shell
  script; about 8k lines of workflow YAML and bash hold `|| true` and
  exit-3-as-green paths.
- **Slower session pull requests**: 1.6 times the commits, 3 times the
  hours.

## Ranked causes (J, adversarial view)

1. **Coupling between engine and judgement**: Go deciding what the agent
   sees and says.
2. **Untested error branches** in the state machine; happy paths are
   covered (`pending.txt` holds 1 line), failure branches stop silently.
3. **Churn**: 97 commits in 4 days, 316 fixes in a month, each tuned and
   measured on the case that raised it.
4. **Unclear contracts**: an issue's budget, Verification and try
   checked by no role.
5. **Large files and special cases**: `engine.go` at 4,316 lines; role
   names checked in the engine.

## Practice elsewhere (general knowledge, not measured)

- **Orchestration is deterministic code**; the model sits at the nodes
  that judge, with search and read tools, not pre-chewed context.
- **Changes are gated by held-out evals**; prompts are
  regression-tested.

## Limits

- Bug classes judged from titles, one reader, 120 of 325.
- Fixes per KLOC divide all-time fixes by today's lines; moved files
  matched by path.
- "Since the budget" has no control: releases (v0.91 to v0.93), models
  and the review regime changed the same days.
- Both analysts are models of one family; agreement is weak evidence.

[#2216]: https://github.com/JN0V/workline/issues/2216
[#2218]: https://github.com/JN0V/workline/issues/2218
[#2220]: https://github.com/JN0V/workline/issues/2220
[#2222]: https://github.com/JN0V/workline/issues/2222
[#2226]: https://github.com/JN0V/workline/issues/2226
[#2230]: https://github.com/JN0V/workline/issues/2230
[#2272]: https://github.com/JN0V/workline/issues/2272
[#2273]: https://github.com/JN0V/workline/issues/2273
[#2276]: https://github.com/JN0V/workline/issues/2276
[#2277]: https://github.com/JN0V/workline/issues/2277
[#2289]: https://github.com/JN0V/workline/issues/2289
[#2291]: https://github.com/JN0V/workline/issues/2291
[#2297]: https://github.com/JN0V/workline/issues/2297
[#2304]: https://github.com/JN0V/workline/issues/2304
[#2306]: https://github.com/JN0V/workline/issues/2306
[#2313]: https://github.com/JN0V/workline/issues/2313
[#2337]: https://github.com/JN0V/workline/issues/2337
[#2349]: https://github.com/JN0V/workline/issues/2349
[#2384]: https://github.com/JN0V/workline/issues/2384
[#2390]: https://github.com/JN0V/workline/issues/2390
