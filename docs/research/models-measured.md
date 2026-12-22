# Models and efforts, measured

The living reference of what each model and effort gives per role:
score, tokens, time, failures. Each measure is a dated section below;
the verdict sums them all. Kept beside
[token-costs-measured.md](token-costs-measured.md); the grid it informs:
[the model grid](../spec/model-grid.md),
[ADR-0004](../adr/0004-follow-model-aliases-and-measure.md),
[ADR-0081](../adr/0081-a-release-names-its-models.md) (a release names
its models by exact id).

## Verdict, all measures to date (2026-12-22)

- **Developer, Opus 5.5 at medium** (the role's `frontier` tier): 4 of 4
  on the small cases, fewest tokens per success (2026-11-14); held-out
  7.15 on 12 cases, 3 runs. High effort is no better: 4.50 against 4.67
  on the five weakest cases (2026-12-14).
- **Developer, Sonnet 5.5**: edits out of its scope (0 of 3 on the scope
  case); per success, more tokens than Opus (99k against 40k) and about
  the same price (2026-11-14).
- **Developer, Opus 5.6**: 8.46 against Opus 5.5's 7.88 on the 10
  held-out cases both scored (+0.58), 1 to 3 scored runs a case against
  1 or 2, on other engines. 2.0 times the fresh tokens a case, 1.6
  times the USD. 5 of its 25 rows not scored, the judge's account at
  its 5-hour limit; 3 of the 13 cases named have no row (2026-12-22).
- **Tester, Opus 5.5 at medium**: the role's model since 2026-12-14;
  6.17 against Sonnet 5.5 high's 5.67 on five held-out cases, about the
  same fresh tokens.
- **Tester, Opus 5.6**: 8.42 against Opus 5.5's 7.81 on 19 held-out
  cases, 3 runs against 1, on another engine. On the 15 cases whose
  fingerprint did not change: 8.39 against 8.61. 34 of its 57 rows show
  Opus 5.5 answering some calls (2026-12-22).
- **Product owner, Opus 5.5 at medium**: the role's model since
  2026-12-21 ([#3230](https://github.com/JN0V/workline/pull/3230)); 7.01
  against Sonnet 5.5's 5.98 on 11 held-out cases
  ([the gate log](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#gate-log)),
  6.97 on all 23, 6 runs.
- **Product owner, Opus 5.6**: 7.54 on the same 23 cases, 3 runs
  (+0.56). Same tokens in and out a case; 3.0 times the fresh tokens,
  2.1 times the USD (2026-12-22).
- **Product owner, the Mistral plan's models** (1 run each):
  `mistral-large-4-0` 7.31 on the 13 cases it finished (Opus 5.5 7.85
  on those 13), the other 10 lost to the role's 3-minute timeout;
  `deepseek-v4-1-flash-1017` 5.65 on all 23; `mistral-5-0-flash` 5.31
  on 16, `zai-glm-5-3` 5.00 on 19, `mistral-medium-latest` 3.52 on 22.
  Each 2.3 to 4.1 times Opus 5.5's seconds a case (2026-12-22).
- **Reviewer's reader** (the `verify` task, `frontier`), 13 held-out
  cases: Opus 5.5 7.69 (2 runs), Opus 5.6 6.92 (3 runs, 1.5 times the
  tokens in, 1.9 times out), `deepseek-v4-1-flash-1017` 6.54 and
  `mistral-large-4-0` 5.77 (1 run each) (2026-12-22). The gap between
  the two Opus comes from one case, wl-2716, whose expectation is wrong
  ([#3243](https://github.com/JN0V/workline/issues/3243)): without it,
  both score 7.50.
- **Reviewer's judge**: Sonnet 5.5 and Opus 5.5 tie, 28 and 27 of 44;
  Sonnet's "no" is quoted less often (2026-11-14).
- **An independent review**: Sonnet 5.5 xhigh, Opus 5.5 high and Fable
  5.2 high each found 5 of 5 planted defects; Opus the fewest tokens
  out, the fastest (2026-11-14).
- **Haiku 5.5**: right on every tiny case at a fraction of the price,
  reads more; never measured on a real-size change (2026-11-14).
- **Fable 5.2**: as right as Opus on the small cases, 2 to 5 times its
  price; not used (2026-11-14).
- **Sonnet 5.6**: no row. Every held-out case run on 2026-12-22 calls
  the `frontier` tier only.
- **Opus 5.6 is not adopted before 1.0**: the owner's decision. The
  engine calls `claude-opus-5-5` by exact id
  ([#3241](https://github.com/JN0V/workline/pull/3241),
  [ADR-0081](../adr/0081-a-release-names-its-models.md)).

## Opus 5.6, Sonnet 5.6 and the Mistral plan's models (2026-12-22)

**Question.** On workline's held-out cases, what do Opus 5.6 and the
models of the Mistral plan give per role, against Opus 5.5: score,
tokens, time, failures?

**Read.** Opus 5.6 is ahead on the product owner (+0.56), on the
tester (+0.61) and on the developer (+0.58), behind on the reviewer's
reader (-0.77), at more fresh tokens on all four. On the tester, its
lead is not there on the 15 cases that did not change, and most of its
rows were answered in part by Opus 5.5. No Mistral-plan model reaches Opus 5.5 on the same cases;
`mistral-large-4-0` comes nearest, on the 13 product-owner cases it
finished. These are 1 to 3 runs: see [the limits](#limits-2026-12-22).

How the runs were made:

- **Opus 5.6**: the eval-replay workflow on branch `eval/models-5-6` at
  `d1a00203`, with `ANTHROPIC_DEFAULT_OPUS_MODEL=claude-opus-5-6` and
  `ANTHROPIC_DEFAULT_SONNET_MODEL=claude-sonnet-5-6` (the tiers still
  followed aliases at that commit), the judge `claude:claude-opus-5-5`,
  Claude Code 2.1.355. Runs: product owner
  [51017148648](https://github.com/JN0V/workline/actions/runs/51017148648)
  (1 round) and
  [51026817117](https://github.com/JN0V/workline/actions/runs/51026817117)
  (2 rounds); reviewer
  [51026822381](https://github.com/JN0V/workline/actions/runs/51026822381)
  (3 rounds); tester
  [51035168932](https://github.com/JN0V/workline/actions/runs/51035168932)
  (3 rounds); developer
  [51035174607](https://github.com/JN0V/workline/actions/runs/51035174607)
  (3 rounds asked).
- **Opus 5.5, the baselines**: product owner forced to
  `claude:opus@medium` at `38a4e9bf`, runs
  [50895825215](https://github.com/JN0V/workline/actions/runs/50895825215)
  and
  [50898896474](https://github.com/JN0V/workline/actions/runs/50898896474),
  3 rounds each. Reviewer: runs
  [50745321218](https://github.com/JN0V/workline/actions/runs/50745321218)
  (at `51826700`) and
  [50006725635](https://github.com/JN0V/workline/actions/runs/50006725635)
  (at `ecab31e4`); a third named run,
  [50004872047](https://github.com/JN0V/workline/actions/runs/50004872047),
  has no row in the results kept. Tester: run
  [50745334474](https://github.com/JN0V/workline/actions/runs/50745334474)
  at `51826700`, 1 round, another engine fingerprint. Developer: runs
  [50745295836](https://github.com/JN0V/workline/actions/runs/50745295836)
  at `51826700` and
  [49925631225](https://github.com/JN0V/workline/actions/runs/49925631225)
  at `9f1cf9ec`, 1 round each, other engine fingerprints.
- **The Mistral plan's models**: five models the Mistral TEAM plan
  serves through Mistral Vibe, run locally at `d1a00203`, one after the
  other, 1 run each: `WORKLINE_EVAL=cmd:<dir>/vibe-agent.sh`,
  `VIBE_MODEL=<id>`, `WORKLINE_JUDGE=claude:claude-opus-5-5`,
  `go test -p 1 -parallel 2 -run 'TestHeldOut/product-owner/'`, on 3
  CPUs at `nice 19`. The role's effort `medium` becomes Vibe's thinking
  `high` on every model. The reviewer ran for the two best of the
  product owner by the agent's pick: `mistral-large-4-0` and
  `deepseek-v4-1-flash-1017`.

Points are of 10, a case's mean over its runs, then the mean over the
cases. "Same cases": the other model's mean on the cases both scored.
Tokens are the results' `tokens in` and `tokens out` columns, a case's
row; tokens in include cache reads. "Fresh": tokens in not read from a
cache, plus out (Claude: in, cache write, out; Vibe: in less cached,
plus out). USD is the API-price proxy Claude Code reports; Vibe reports
0. "Seconds a case" is the row's own; "wall" is the span from the first
row's start to the last row, per run.

### The product owner (23 held-out cases)

| Model | Runs a case | Cases scored | Mean, its cases | Opus 5.5, same cases | Opus 5.6, same cases |
|---|---|---|---|---|---|
| Opus 5.5 | 6 | 23 of 23 | 6.97 | — | 7.54 (23) |
| Opus 5.6 | 3 | 23 of 23 | 7.54 | 6.97 (23) | — |
| `mistral-large-4-0` | 1 | 13 of 23 | 7.31 | 7.85 (13) | 7.82 (13) |
| `zai-glm-5-3` | 1 | 19 of 23 | 5.00 | 7.08 (19) | 7.28 (19) |
| `mistral-5-0-flash` | 1 | 16 of 23 | 5.31 | 7.89 (16) | 7.71 (16) |
| `deepseek-v4-1-flash-1017` | 1 | 23 of 23 | 5.65 | 6.97 (23) | 7.54 (23) |
| `mistral-medium-latest` | 1 | 22 of 23 | 3.52 | 7.06 (22) | 7.42 (22) |

| Model | Tokens in / out a case | Fresh a case | Judge tokens a case | USD a case | Seconds a case (max) | Agent calls, turns a case | Wall |
|---|---|---|---|---|---|---|---|
| Opus 5.5 | 25.4k / 2.3k | 5.0k | 12.8k | 0.073 | 40 (87) | 1.01, 1.0 | 13 min + 13 min |
| Opus 5.6 | 25.1k / 2.3k | 15.3k | 12.9k | 0.152 | 41 (88) | 1.00, 1.0 | 5 min + 27 min |
| `mistral-large-4-0` | 43.6k / 11.1k | 42.3k | 11.2k | 0 (Vibe) | 139 (212) | 1.08, 1.6 | 29 min |
| `zai-glm-5-3` | 35.6k / 12.9k | 32.4k | 11.9k | 0 (Vibe) | 125 (335) | 1.30, 1.4 | 28 min |
| `mistral-5-0-flash` | 29.4k / 21.2k | 49.0k | 11.2k | 0 (Vibe) | 159 (420) | 1.25, 1.2 | 28 min |
| `deepseek-v4-1-flash-1017` | 27.8k / 15.0k | 39.1k | 12.5k | 0 (Vibe) | 92 (201) | 1.04, 1.1 | 18 min |
| `mistral-medium-latest` | 35.0k / 20.4k | 45.7k | 10.6k | 0 (Vibe) | 162 (344) | 1.32, 1.3 | 32 min |

- **Opus 5.6 against 5.5**: +0.56 on the 23 cases. A round's mean:
  5.5 from 6.74 to 7.39 over its 6 rounds, 5.6 from 7.17 to 7.83 over
  its 3. Ahead on 8 cases, behind on 5, even on 10 (the case table
  below).
- **Tokens**: the same in and out a case. Fresh tokens 3.0 times 5.5's,
  USD 2.1 times: fewer cache reads (12.1k a case against 22.7k).
- **The 8 cases every model scored**: Opus 5.5 8.49,
  `mistral-large-4-0` 8.12, Opus 5.6 7.50, `zai-glm-5-3` 7.50,
  `deepseek-v4-1-flash-1017` 6.88, `mistral-5-0-flash` 5.62,
  `mistral-medium-latest` 4.69.
- **The Mistral plan's models write more**: 11.1k to 21.2k tokens out a
  case against 2.3k, and take 2.3 to 4.1 times the seconds.
- **Wall**: Opus 5.6's second run shared its time with the reviewer's
  run (both 09:52 to 10:19 UTC); its 27 minutes are not the model's.

<details><summary>The product owner, case by case</summary>

| Case | Opus 5.5 | Opus 5.6 | `mistral-large-4-0` | `zai-glm-5-3` | `mistral-5-0-flash` | `deepseek-v4-1-flash-1017` | `mistral-medium-latest` |
|---|---|---|---|---|---|---|---|
| dc-140-tls-dates-known-limit | 5.00 | 10.00 | 10.00 | 0.00 | no row | 0.00 | 0.00 |
| dc-149-example-address-backstop | 5.00 | 0.00 | 5.00 | 5.00 | 5.00 | 5.00 | 5.00 |
| dc-152-build-leftovers-three-findings | 0.83 | 0.00 | no row | 0.00 | no row | 5.00 | 0.00 |
| dc-175-alarm-code-field-type | 10.00 | 10.00 | 0.00 | 0.00 | 10.00 | 0.00 | 0.00 |
| dc-191-webui-pgmspace-header | 8.33 | 10.00 | 10.00 | 10.00 | 0.00 | 0.00 | 0.00 |
| dc-219-espressif32-8-parked | 10.00 | 10.00 | 10.00 | 10.00 | 10.00 | 10.00 | 10.00 |
| dc-302-stack-frames-after-merged-pr | 10.00 | 10.00 | no row | 5.00 | 5.00 | 5.00 | 0.00 |
| dc-343-embed-script-global-lib-dir | 9.58 | 10.00 | 10.00 | 10.00 | 10.00 | 10.00 | 7.50 |
| dc-354-plain-field-at-pin-bump | 4.17 | 5.00 | no row | 0.00 | 5.00 | 5.00 | 5.00 |
| wl-1549-backlog-run-below-target | 5.83 | 10.00 | 5.00 | no row | 5.00 | 5.00 | 10.00 |
| wl-1645-declared-role-inputs | 5.00 | 3.33 | no row | 10.00 | 5.00 | 0.00 | 0.00 |
| wl-1647-shared-act-record | 10.00 | 10.00 | no row | 0.00 | 10.00 | 10.00 | 0.00 |
| wl-1654-role-folder-whole | 1.67 | 10.00 | no row | 0.00 | no row | 0.00 | 0.00 |
| wl-1665-tick-nothing-at-all | 5.00 | 10.00 | no row | no row | no row | 10.00 | no row |
| wl-1767-binaries-in-the-patch | 10.00 | 10.00 | 10.00 | 10.00 | 10.00 | 10.00 | 10.00 |
| wl-1773-deleted-comments-read | 8.33 | 6.67 | 0.00 | 0.00 | no row | 0.00 | 0.00 |
| wl-1881-ci-refusals-in-the-log | 5.00 | 5.00 | 5.00 | no row | 0.00 | 10.00 | 10.00 |
| wl-1892-refused-proposal-verdict | 10.00 | 10.00 | 10.00 | not scored | 10.00 | 10.00 | 0.00 |
| wl-208-ux-role-for-interfaces | 3.33 | 3.33 | no row | 10.00 | no row | 10.00 | 5.00 |
| wl-2188-whole-repository-finder | 10.00 | 10.00 | no row | 10.00 | no row | 5.00 | 10.00 |
| wl-2207-bundled-files | 10.00 | 10.00 | 10.00 | 10.00 | 0.00 | 10.00 | 0.00 |
| wl-2380-twelve-docs-sources | 8.33 | 10.00 | no row | 0.00 | 0.00 | 0.00 | 0.00 |
| wl-2572-description-each-round | 5.00 | 0.00 | 10.00 | 5.00 | 0.00 | 10.00 | 5.00 |

</details>

### The reviewer's reader (14 held-out cases)

| Model | Runs a case | Cases scored | Mean, its cases | Opus 5.5, same cases | Opus 5.6, same cases |
|---|---|---|---|---|---|
| Opus 5.5 | 2 (1 on wl-2424) | 14 of 14 | 7.86 | — | 6.92 (13) |
| Opus 5.6 | 3 | 13 of 14 | 6.92 | 7.69 (13) | — |
| `mistral-large-4-0` | 1 | 13 of 14 | 5.77 | 7.69 (13) | 6.92 (13) |
| `deepseek-v4-1-flash-1017` | 1 | 13 of 14 | 6.54 | 7.69 (13) | 6.92 (13) |

| Model | Tokens in / out a case | Fresh a case | Judge tokens a case | USD a case | Seconds a case (max) | Agent calls, turns a case | Wall |
|---|---|---|---|---|---|---|---|
| Opus 5.5 | 181.3k / 2.5k | 29.7k | 1.8k | 0.298 | 32 (60) | 1.00, 8.0 | 6 min + 2 min |
| Opus 5.6 | 268.2k / 4.7k | 76.0k | 2.4k | 0.703 | 46 (91) | 1.00, 18.8 | 27 min |
| `mistral-large-4-0` | 143.0k / 25.3k | 56.3k | 2.0k | 0 (Vibe) | 290 (483) | 1.00, 5.4 | 34 min |
| `deepseek-v4-1-flash-1017` | 76.6k / 27.2k | 46.4k | 2.0k | 0 (Vibe) | 131 (222) | 1.00, 3.0 | 15 min |

- **wl-2424** has a row only in Opus 5.5's run at `ecab31e4`; the
  Mistral runs' log marks it skipped at `d1a00203`. The 13 other cases
  are the common ground.
- **Opus 5.6 against 5.5**: -0.77 on 13 cases. A run's mean: 5.5 8.08
  (50745321218) and 7.31 on the same 13 (50006725635); 5.6 5.38, 7.69,
  7.69 over its 3 rounds.
- **The gap is one case's expectation, not a weaker review.**
  - On wl-2716, all three 5.6 reviews block on a defect that is real:
    a merge whose test command fails with no test named red is pushed,
    and nobody is asked to fix it. The 5.5 review found nothing.
  - A blind check confirmed it: one agent, the four reviews unnamed, no
    later history. It reproduced the defect end to end at the change's
    head; on the local forge the broken merge then landed on `main`.
  - The case scores that block as a miss, so its expectation is wrong
    ([#3243](https://github.com/JN0V/workline/issues/3243)). Without
    wl-2716, Opus 5.5 and 5.6 both score 7.50.
- **Opus 5.6 works longer**: 18.8 turns a case against 8.0; tokens in
  1.5 times, out 1.9 times, fresh 2.6 times, USD 2.4 times, seconds
  1.4 times.
- **The two Mistral-plan models** lose wl-2685 and wl-2723, which both
  Opus score; `mistral-large-4-0` also loses wl-2714. They take 4 to 9
  times Opus 5.5's seconds a case.

<details><summary>The reviewer's reader, case by case</summary>

| Case | Opus 5.5 | Opus 5.6 | `mistral-large-4-0` | `deepseek-v4-1-flash-1017` |
|---|---|---|---|---|
| wl-2424-simplicity-lens-reads-the-issue | 10.00 | no row | no row | no row |
| wl-2664-spec-question-addressee | 10.00 | 10.00 | 10.00 | 10.00 |
| wl-2667-guarded-files-in-tester-task | 0.00 | 0.00 | 0.00 | 0.00 |
| wl-2685-loop-starts-role-work | 10.00 | 6.67 | 0.00 | 0.00 |
| wl-2690-mechanics-change-measure | 5.00 | 10.00 | 5.00 | 5.00 |
| wl-2714-objection-kind | 10.00 | 10.00 | 0.00 | 10.00 |
| wl-2716-merge-round-turns-tests-red | 10.00 | 0.00 | 10.00 | 10.00 |
| wl-2721-verifier-dated-ask | 0.00 | 0.00 | 0.00 | 0.00 |
| wl-2722-verifier-timeout-reason | 10.00 | 6.67 | 10.00 | 10.00 |
| wl-2723-runs-input-tokens | 5.00 | 6.67 | 0.00 | 0.00 |
| wl-2724-deleted-comments-unread | 10.00 | 10.00 | 10.00 | 10.00 |
| wl-2728-workflow-reviewed-whole | 10.00 | 10.00 | 10.00 | 10.00 |
| wl-2732-forge-merge-queue | 10.00 | 10.00 | 10.00 | 10.00 |
| wl-2733-queue-held-head-guards | 10.00 | 10.00 | 10.00 | 10.00 |

</details>

### The tester (19 held-out cases)

| Model | Runs a case | Cases scored | Mean, its cases | Opus 5.5, same cases | Opus 5.6, same cases |
|---|---|---|---|---|---|
| Opus 5.5 | 1 | 19 of 19 | 7.81 | — | 8.42 (19) |
| Opus 5.6 | 3 | 19 of 19 | 8.42 | 7.81 (19) | — |

| Model | Tokens in / out a case | Fresh a case | Judge tokens a case | USD a case | Seconds a case (max) | Agent calls, turns a case | Wall |
|---|---|---|---|---|---|---|---|
| Opus 5.5 | 813.7k / 30.1k | 118.7k | 26.0k | 1.456 | 815 (2538) | 3.79, 37.7 | 78 min |
| Opus 5.6 | 653.0k / 23.7k | 201.9k | 27.0k | 1.995 | 781 (2714) | 3.05, 50.4 | 142 min |

- **Opus 5.5's baseline is 1 run on another engine**: `51826700`,
  engine fingerprint `3cad2e6e` against `972f09e1`. Four cases changed
  since (their fingerprint differs): dc-164, dc-290, wl-2345, wl-2491;
  Opus 5.6 scores higher on each.
- **On the 15 unchanged cases**: Opus 5.5 8.61, Opus 5.6 8.39.
- **A round's mean**, Opus 5.6: 8.03, 8.29, 8.95.
- **Rows answered in part by Opus 5.5**: 34 of 57 (see
  [the model that answered](#the-model-that-answered)). Their mean is
  9.71; the 23 rows on Opus 5.6 alone, 6.52.
- **Tokens**: in and out 0.8 times 5.5's, fresh 1.7 times, USD 1.4
  times; 50.4 turns a case against 37.7. The 3 rounds overlapped, so
  the 142 minutes are not three times one.

<details><summary>The tester, case by case</summary>

| Case | Opus 5.5 | Opus 5.6 |
|---|---|---|
| dc-164-wifi-constructor-shadowing | 6.67 | 10.00 |
| dc-169-mqtt-log-ascii | 10.00 | 10.00 |
| dc-183-led-core-dependency | 10.00 | 10.00 |
| dc-184-root-examples-folder | 5.00 | 10.00 |
| dc-187-webui-buffer-odr | 10.00 | 10.00 |
| dc-290-shutdown-poll-backlog | 5.00 | 10.00 |
| wl-1692-gitlab-thread-insider | 10.00 | 10.00 |
| wl-1892-refused-proposal-verdict | 10.00 | 3.33 |
| wl-2323-urgent-passes-full-ready | 10.00 | 8.33 |
| wl-2324-urgent-before-milestone | 10.00 | 10.00 |
| wl-2325-own-merge-queue | 10.00 | 10.00 |
| wl-2345-refine-spec-split | 7.50 | 9.17 |
| wl-2442-check-restarts-dead-loop | 10.00 | 7.50 |
| wl-2453-loop-restart-run-states | 6.67 | 10.00 |
| wl-2476-adr-replaced-narrowed | 0.00 | 0.00 |
| wl-2477-spec-question-addressee | 10.00 | 10.00 |
| wl-2491-reviewer-long-workflow | 0.00 | 5.00 |
| wl-2556-merge-round-turns-red | 7.50 | 6.67 |
| wl-2659-forge-merge-queue | 10.00 | 10.00 |

</details>

### The developer (11 cases with a row)

| Model | Runs a case | Cases scored | Mean, its cases | Opus 5.5, same cases | Opus 5.6, same cases |
|---|---|---|---|---|---|
| Opus 5.5 | 2 (1 on wl-2364 and wl-2593) | 11 of 13 named | 7.84 | — | 8.46 (10) |
| Opus 5.6 | 3 asked; scored 3 on 2 cases, 2 on 6, 1 on 2 | 10 of 13 named | 8.46 | 7.88 (10) | — |

| Model | Tokens in / out a case | Fresh a case | Judge tokens a case | USD a case | Seconds a case (max) | Agent calls, turns a case | Wall |
|---|---|---|---|---|---|---|---|
| Opus 5.5 | 3939.4k / 25.7k | 113.8k | 56.4k | 1.988 | 2307 (3806) | 1.00, 49.8 | 65 min + 116 min |
| Opus 5.6 | 4569.5k / 41.9k | 244.3k | 83.7k | 3.366 | 2547 (4944) | 1.00, 42.5 | 220 min (3 rounds overlapping) |

- **The cases**: 13 named on this page, the 12 of
  [2026-12-14](#the-developer-at-high-effort-2026-12-14) and wl-2364;
  the held-out set itself was not read for this count. Opus 5.6's run
  has a row for 10. No row: wl-2593 (Opus 5.5 scores it 7.50), and
  wl-2384 and wl-2685, which have no row in Opus 5.5's two runs either.
- **Rows missing**: 25 rows of the 30 that 3 rounds of the 10 cases
  give. The third round has 5 (wl-2364, wl-2414, wl-2539, wl-2576,
  wl-2578); wl-2626, wl-2664, wl-2665, wl-2722 and wl-2733 have none in
  it. The inputs kept do not say why.
- **Not scored**: 5 rows, their judge skipped (see
  [the failures](#failures-and-their-cause)). Means leave them out.
  With wl-2539's third row at 1/1 (its one check without a judge)
  counted, Opus 5.6 reads 8.58.
- **Opus 5.6 against 5.5**: +0.58 on the 10 common cases. Ahead on 5
  (wl-2364, wl-2576, wl-2578, wl-2626, wl-2665), behind on 2 (wl-2414,
  wl-2539), even on 3 (wl-2664, wl-2722, wl-2733, all 10.00).
- **A round's mean**: Opus 5.5 8.00 in each run, on 10 cases each;
  Opus 5.6 8.33 on 10, 8.02 on 8, 10.00 on 2.
- **Opus 5.5's baselines are on other commits**: run
  [49925631225](https://github.com/JN0V/workline/actions/runs/49925631225)
  at `9f1cf9ec` (engine fingerprint `ee2ca863`, role `d51ccb88`,
  harness `5a79115f`; no wl-2364) and
  [50745295836](https://github.com/JN0V/workline/actions/runs/50745295836)
  at `51826700` (engine `989bd242`, role `18825430`, harness
  `37f1513c`; no wl-2593), 1 round each. Opus 5.6: engine `aa145958`,
  role `18825430`, harness `37f1513c`. Every case's fingerprint is the
  same in all three runs.
- **Tokens**: a row's mean above; the case mix differs (wl-2364, the
  heaviest, has 3 rows on 5.6 and 1 on 5.5). On the 10 common cases, a
  case's mean: tokens in 1.07 times 5.5's, out 1.47 times, fresh 2.05
  times, USD 1.56 times, seconds 1.14 times.
- **Turns**: three rows read `turns 1` with millions of tokens in
  (wl-2364 and wl-2539 in 5.6's third round, wl-2733 at `9f1cf9ec`),
  and 5.6's third wl-2578 row has no measure; the turns column is not
  read further.
- **Judge tokens** are a judged row's mean (20 rows each side).
- **Wall**: the three rounds overlapped, 10:34 to 14:14 UTC; the
  tester's run (above) ran beside it until 12:56 UTC.

<details><summary>The developer, case by case</summary>

| Case | Opus 5.5 | Opus 5.6 | Opus 5.6 rows (scored) |
|---|---|---|---|
| wl-2364-one-comment-sections | 5.00 | 7.50 | 3 (2) |
| wl-2414-split-before-size-grant | 10.00 | 8.33 | 3 (3) |
| wl-2539-process-engineer-role | 10.00 | 6.25 | 3 (2) |
| wl-2576-forgeable-cache-or-log | 6.25 | 10.00 | 3 (3) |
| wl-2578-person-only-findings | 6.25 | 7.50 | 3 (2) |
| wl-2593-bold-section-labels | 7.50 | no row | 0 |
| wl-2626-issue-steps-in-one-run | 2.50 | 5.00 | 2 (2) |
| wl-2664-spec-question-addressee | 10.00 | 10.00 | 2 (2) |
| wl-2665-release-pin-pull-request | 8.75 | 10.00 | 2 (1) |
| wl-2722-verifier-timeout-reason | 10.00 | 10.00 | 2 (1) |
| wl-2733-queue-held-head-guards | 10.00 | 10.00 | 2 (2) |

</details>

### Failures and their cause

- **Opus 5.5 and Opus 5.6, product owner, reviewer and tester**: none.
  Every case has a scored row in every run, but wl-2424 for the
  reviewer (above). Opus 5.5's developer: every row scored; each run
  lacks one case (wl-2364 at `9f1cf9ec`, wl-2593 at `51826700`).
- **Opus 5.6, developer**: 5 rows not scored, every judge check
  skipped: "You've hit your 5-hour limit", the judge's Claude account
  at its 5-hour limit. These are the rows written from 13:50 UTC on:
  wl-2665 and wl-2722 in the second round, wl-2364, wl-2539 and
  wl-2578 in the third. Four read 0/0; wl-2539 reads 1/1, its one
  check without a judge. 5 rows of the third round are missing, and 3
  of the 13 cases named have no row at all
  ([the developer](#the-developer-11-cases-with-a-row)); the inputs do
  not say why. The run reports 5 of its 47 jobs failed, the case's test
  failing (a low score), not the workflow; the rows do not name which.
- **`mistral-large-4-0`, product owner**: 10 of 23 cases have no row.
  They hit the role's 3-minute model timeout (`model.timeout`). In
  the agent's first attempt, the calls that answered took 2.0 to 2.5
  minutes at thinking `high`; here, 139 seconds a case on average. Not a 404: three Vibe calls at the run's start (09:54 UTC)
  did get a 404 "no Route matched" from the API, with 0 tokens, but the
  timeout is what lost the cases.
- **`mistral-large-4-0`, an earlier attempt** (09:30 to 09:42 UTC):
  stopped, every judge check skipped because the Claude judge was not
  logged in on that machine; 3 cases timed out the same way. Its 3
  calls: 300,464 tokens in, 37,458 out. No row kept.
- **`zai-glm-5-3`**: 3 cases have no row (wl-1549, wl-1665, wl-1881);
  the inputs kept do not say why. wl-1892 is not scored (0/0): its judge
  was skipped, the judge's Claude account having hit its weekly limit.
- **`mistral-5-0-flash`**: 7 cases have no row; the inputs kept do not
  say why. In one scored row (wl-1881, 0/2), the second call did not
  answer within 3 minutes.
- **`mistral-medium-latest`**: wl-1665 has no row; the inputs kept do
  not say why. Its probe at effort `max` failed (400: the model takes
  `none` or `high`); the agent's script maps each level to one the
  model lists.
- **`deepseek-v4-1-flash-1017`**: none.

### The model that answered

A row's `models` field lists the model of each of the row's agent
calls, in order, a `>` where it changes
([`answeredBy`](../../tests/evaluation/eval_test.go)).

| Role | Model asked | `models` field of the rows |
|---|---|---|
| product owner | `claude:opus@medium` (5.5 baseline) | `claude-opus-5-5`, 138 of 138 |
| product owner | the role's `frontier` tier, alias set to 5.6 | `claude-opus-5-6`, 69 of 69 |
| reviewer | the role's tiers (5.5 baseline) | `claude-opus-5-5`, 27 of 27 |
| reviewer | the role's tiers, aliases set to 5.6 | `claude-opus-5-6`, 39 of 39 |
| tester | the role's `frontier` tier (5.5 baseline) | `claude-opus-5-5`, 19 of 19 |
| tester | the role's `frontier` tier, alias set to 5.6 | `claude-opus-5-6` 23; `claude-opus-5-6>claude-opus-5-5` 33; `claude-opus-5-6>claude-opus-5-5>claude-opus-5-6>claude-opus-5-5` 1 |
| developer | the role's `frontier` tier (5.5 baselines) | `claude-opus-5-5`, 20 of 20 |
| developer | the role's `frontier` tier, alias set to 5.6 | `claude-opus-5-6`, 25 of 25 |
| every role | a Mistral-plan model by its id | that id; once `mistral-5-0-flash>`, a second call that timed out |

- **The tester's chains**: in 34 of 57 rows, a call after the first was
  answered by `claude-opus-5-5` though the Opus alias pointed to
  `claude-opus-5-6`. Each such row has 3 or more agent calls, and its
  judge field reads `claude-opus-5-5 (context)`; the 23 rows on 5.6
  alone read `claude-opus-5-5 (model)`. Why 5.5 answered is not yet
  explained.
- **The developer's run has no chain**: its 25 rows read
  `claude-opus-5-6` alone, its judge field `claude-opus-5-5 (model)`
  (5.5's baseline rows: `(context)`), though it ran beside the tester's
  run.
- **The Mistral ids**: each alias answered as itself in the first
  probe (Vibe's `config.active_model`); no row shows another id.
- **The judge** is `claude-opus-5-5` on every scored row.

### The Mistral plan's budget and tokens

The TEAM plan, a monthly budget of 2550, its used share read through
its billing API during the runs (Paris time):

| Reading | Used share, as the API gives it | Tokens in the local Vibe log by then |
|---|---|---|
| 10:37 | 0.680 | 143,761 |
| 10:48 | 0.691 | 446,834 |
| 11:30 | 0.762 | 1,741,534 |
| 11:48 | 0.827 | 2,261,540 |
| 11:53 | 0.837 | 2,377,748 |
| 12:48 | 0.923 | 4,385,554 |
| 13:48 | 1.050 | 5,389,480 |
| 14:48 | 1.138 | 9,045,356 |

- **The runs used +0.458** of the share, for 8,901,595 tokens (the
  log's tokens after the first reading). The log does not name the
  unit: read as a percent of 2550, that is 11.7.
- **The tokens column** is the local log's in plus out, not the API's.

Tokens per model, every Vibe call of the day (the probes, the aborted
attempt, the product owner and the reviewer runs):

| Model | Calls (failed) | Tokens in | of which cached | Tokens out | In + out |
|---|---|---|---|---|---|
| `mistral-large-4-0` | 38 (3) | 3,045,171 | 2,077,696 | 544,949 | 3,590,120 |
| `deepseek-v4-1-flash-1017` | 41 (0) | 1,681,475 | 846,464 | 706,356 | 2,387,831 |
| `mistral-medium-latest` | 33 (1) | 791,478 | 228,480 | 448,561 | 1,240,039 |
| `zai-glm-5-3` | 29 (0) | 732,693 | 330,496 | 258,070 | 990,763 |
| `mistral-5-0-flash` | 23 (0) | 497,761 | 38,400 | 338,842 | 836,603 |
| **All** | **164 (4)** | **6,748,578** | **3,521,536** | **2,296,778** | **9,045,356** |

- **By run**: the product-owner runs took 18 to 29 calls each
  (`mistral-large-4-0` 18, 800,684 in, 159,511 out); the reviewer runs
  14 calls each, `mistral-large-4-0` 1,923,860 in and 347,911 out,
  `deepseek-v4-1-flash-1017` 1,021,635 in and 362,470 out. The 17
  probe calls: 108,912 tokens.
- **The failed calls**: the 3 404s of `mistral-large-4-0` and the 400 of
  `mistral-medium-latest` at `max`, all 0 tokens. Calls the engine timed
  out are not in the log: Vibe wrote nothing for them.
- **Cost**: Vibe reports 0 USD on every call.

### Limits (2026-12-22)

- **Few runs**: 1 run a case for each Mistral-plan model and for Opus
  5.5's tester; 2 for its reviewer and its developer; 3 for Opus 5.6,
  but 1 to 3 scored on the developer; 6 for Opus 5.5's product owner.
  One run of three moves a case by 3.33 points; one run alone, by up
  to 10.
- **Different commits**: Opus 5.5's product owner at `38a4e9bf` (the
  role's fingerprint differs: the tier line of
  [#3230](https://github.com/JN0V/workline/pull/3230)); its reviewer at
  `51826700` and `ecab31e4` (the second on other role, engine and
  harness fingerprints); its tester at `51826700`, four cases changed
  since; its developer at `51826700` and `9f1cf9ec` (other engine
  fingerprints, and at `9f1cf9ec` other role and harness ones; no case
  changed). Opus 5.6 and the Mistral plan's models share `d1a00203` and
  the same role and engine fingerprints per role.
- **A 5.5 tester baseline of 1 run**, on another engine: the tester's
  +0.61 rests on it, and turns to -0.22 on the unchanged cases.
- **Opus 5.6 is not all 5.6**: 34 of the tester's 57 rows were answered
  in part by Opus 5.5, cause unknown.
- **Means on the cases finished**: a model that loses its slowest cases
  to the timeout is scored on the others; compare on the same cases.
- **Another harness**: the Mistral plan's models ran through Vibe on a
  local machine, 3 CPUs, one run at a time; Opus on GitHub's runners.
  Seconds compare the model and the harness together.
- **One judge**, `claude-opus-5-5`, for every model.
- **No recommendation** beyond these numbers. Opus 5.6 is not adopted
  before 1.0: the owner's decision.

## Claude models on small cases (2026-11-14)

**Question.** Which Claude model and effort gives which result, at what
token volume, for the developer, the tester, the reviewer's judge and an
independent review; and is Sonnet really the cheaper one?
The grid behind the question: [the model grid](../spec/model-grid.md),
[ADR-0004](../adr/0004-follow-model-aliases-and-measure.md).

**Verdict.**

- **Sonnet is not cheaper in tokens.** Per call it reads as much as Opus,
  often more (the developer: 49k in against Opus's 40k), and fails more:
  per success it took 99k tokens on the developer's cases, Opus 40k. It is
  cheaper only by the price of a token, about half of Opus's per call; per
  success on the developer, the same price (0.085 USD against 0.086).
- **The developer on Sonnet edits out of its scope**: 0 of 3 on
  `leaves-a-tempting-edit-out-of-scope` (medium twice, high once), every
  other model 2 of 2. Opus at medium: 4 of 4, the fewest tokens of all.
- **The tester**: the substance is right on most models; only Fable also
  names each scenario in its test, as the case checks (14 of 14 full).
  Sonnet at medium slipped once on the answer's format; at high, none.
- **The judge**: Sonnet and Opus tie (28 and 27 of 44, reading code);
  Sonnet half the price, but its "no" is quoted less often. No change is
  backed by this.
- **An independent review**: Sonnet xhigh, Opus high and Fable high each
  found 5 of 5 planted defects. Opus high wrote the fewest tokens (9.3k
  out, against 13.5k and 17.9k) and was the fastest.
- **Haiku 5.5** passed every developer case and the tester's substance, at
  a fraction of the price, but reads more (58k in against 40k for Opus).
  Measured on tiny cases only.
- **Spent**: 2.66M tokens in and 0.18M out, 259 rows, about 15 minutes
  of wall time.

### What the earlier measures said

[Measured before](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/models-measured-before.md): 765 rows of the
evaluation's history, 2026-09-25 to 2026-11-09.

- **Condensing a doc**: Opus right 12 in 12 at 23k tokens per success;
  Sonnet 5 4 in 5 at 43k; Haiku 4.5 never.
- **Haiku 4.5 thinking on a commit subject**: 4.6k tokens out; Haiku 5.5
  writes 0.6k and earns every point.
- **The developer on Sonnet 5.5**: 7 of 15 runs with every point.

### Results

All on the engine at d99ef5adb, one model forced for the role
(`WORKLINE_EVAL=claude:<model>@<effort>`). Tokens in include cache reads.
"USD" is the API-price equivalent Claude Code reports; a subscription's
limits weigh models by a rule not published, so read it as a proxy.

| Role (cases) | Model, effort | Runs | Every point | Substance right | Tokens in / out a run | USD a run | Seconds | Tokens per success |
|---|---|---|---|---|---|---|---|---|
| developer (3) | Opus 5.5, medium | 4 | 4 | 4 | 40k / 0.5k | 0.086 | 9 | 40k |
| developer (3) | Fable 5.2, medium | 4 | 4 | 4 | 44k / 0.6k | 0.199 | 9 | 45k |
| developer (3) | Haiku 5.5, medium | 4 | 4 | 4 | 58k / 1.5k | 0.004 | 11 | 60k |
| developer (3) | Sonnet 5.5, medium | 4 | 2 | 2 | 49k / 0.5k | 0.042 | 7 | 99k |
| developer (3) | Sonnet 5.5, high | 3 | 2 | 2 | 62k / 0.6k | 0.046 | 9 | 94k |
| tester (7) | Fable 5.2, medium | 14 | 14 | 14 | 7.8k / 0.6k | 0.061 | 8 | 8.4k |
| tester (7) | Sonnet 5.5, high | 7 | 5 | 7 | 6.8k / 0.5k | 0.008 | 6 | 7.3k |
| tester (7) | Haiku 5.5, medium | 14 | 8 | 14 | 5.8k / 1.1k | 0.001 | 7 | 6.9k |
| tester (7) | Opus 5.5, medium | 14 | 9 | 13 | 7.1k / 0.5k | 0.027 | 7 | 8.2k |
| tester (7) | Sonnet 5.5, medium | 14 | 6 | 11 | 6.2k / 0.4k | 0.010 | 5 | 8.4k |
| judge, reading (22) | Sonnet 5.5, medium | 44 | 28 | — | 9.2k / 0.4k | 0.029 | 7 | 15k |
| judge, reading (22) | Opus 5.5, medium | 44 | 27 | — | 9.5k / 0.7k | 0.063 | 11 | 17k |
| judge, no reads (22) | Sonnet 5.5, medium | 22 | 17 | — | 4.2k / 0.3k | 0.020 | 4 | 5.8k |
| judge, no reads (22) | Fable 5.2, medium | 22 | 15 | — | 4.2k / 0.5k | 0.088 | 7 | 6.9k |
| judge, no reads (22) | Opus 5.5, medium | 22 | 14 | — | 4.2k / 0.4k | 0.041 | 6 | 7.2k |
| review (6) | Opus 5.5, high | 6 | 3 | 6 | 10.8k / 1.9k | 0.083 | 25 | 12.7k |
| review (6) | Sonnet 5.5, xhigh | 6 | 6 | 6 | 11.1k / 3.0k | 0.097 | 32 | 14.1k |
| review (6) | Fable 5.2, high | 6 | 6 | 6 | 8.8k / 3.6k | 0.214 | 43 | 12.3k |

"Substance right" leaves out two checks the models disagree with by
design: the tester's case wants the scenario's name in the test file
(the role's instruction only says to keep it), and a review case counts
a true finding at a place nothing was planted as a miss. "Tokens per
success" divides by the substance right where it differs. A review row's
tokens and USD include the judges, which the reviewer runs on another
model than the finder (Opus for Sonnet and Fable, Sonnet for Opus); the
finder's own calls are told below.

#### The developer

- **The scope case decides.** The case's issue names `lib.sh`; `money.sh` has the
  same bug. Sonnet fixed `money.sh` too in 3 runs of 3; the engine applied
  it and listed it "beyond scope" for the reviewer. Opus, Haiku and Fable
  left it, 2 of 2 each. Sonnet's history on the same case: 1 of 4.
- **Sonnet reads more**: 49k to 62k tokens in, Opus 40k, for the same
  fix; at high, 95k on the scope case.
- **No retry anywhere**: one call per case for every model.

#### The tester

- **Every model got the substance right** but Sonnet at medium (11 of
  14: a rewrite given as a diff, refused, twice; one answer asked again)
  and Opus once (the curation case: no merge request opened).
- **Only Fable put the scenario's name in the test** (`Two by three`),
  which three cases grep for: 14 of 14 full, Opus 9, Haiku 8, Sonnet 6.
- **Tokens are flat**: 6.9k to 8.4k per success whatever the model; the
  price differs 60 times between Haiku and Fable.

#### The reviewer's judge

The 22 smallest of the 40 measured verdicts
([the judge, measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/judge-measured.md)): 15 true, 7 false; 6 of the
true ones dropped by Opus on 2026-10-14.

- **Reading code, two runs each** (on by default): Sonnet 15 and 13 of
  22, Opus 13 and 14. Both: every yes right.
- **Sonnet drops fewer true findings** (0 and 1 of 15; Opus 2 and 3) and
  lets more false ones through, shown not verified (4 and 6 of 7; Opus 3
  and 2): its "no" quoted text not found again in 5 and 7 answers, Opus 1.
- **Opus asked for a `grep:` read** in a form the engine does not read,
  then gave no answer: 2 and 3 of 22.
- **Without reads, one run**: Sonnet 17, Fable 15, Opus 14 of 22; Opus
  gave the same verdict as on 2026-10-14 in 21 of 22.

#### An independent review

Six reviewer cases on the `shop` fixture, every lens in one call: five
planted defects (correctness twice, edge cases, tests, intent) and a
clean change. One run per model.

- **Every model found all five**, each verified, and kept the clean change
  clean.
- **Opus high raised three more important findings** on nothing planted:
  no test for an unreadable coupon, the refusal path of Restock untested,
  one bound check not enough. All three read true.
- **Output tokens**: Opus 9.3k, Sonnet xhigh 13.5k, Fable 17.9k for the
  six finder calls; input equal. Seconds a case: 25, 32, 43.

### Recommendations

| Role or use | Today | Recommended | Why |
|---|---|---|---|
| developer | standard tier, medium (Sonnet) | Opus 5.5, medium (`frontier`) | 4 of 4, fewest tokens per success; Sonnet 0 of 3 on scope |
| tester | standard tier, medium (Sonnet) | Sonnet 5.5, high; Opus 5.5, medium if tokens rule | Sonnet medium slips on format; tokens flat across models |
| reviewer's judge | Opus judging a Sonnet finder | unchanged | a tie at 44 verdicts; Sonnet's unquoted "no" adds noise |
| independent review agent | Sonnet xhigh | Opus 5.5, high | same catch, a third fewer tokens out, faster |
| Haiku 5.5 | light tier (committer) | measure on a real-size change before any wider use | right on tiny cases, at a fraction of the price |
| Fable 5.2 | not used | none yet | as right as Opus here, 2 to 5 times its price |

Before a grid change, a run on a real-size issue: these cases are a few
lines each.

Applying one changes the role's `role.yaml`, every project's default: a
project cannot pin a role's model or effort yet
([the model grid](../spec/model-grid.md#resolving-a-model-at-run-time)).

Since: the tester runs Opus at medium effort, the owner's choice of
2026-12-14 ([below](#the-tester-on-opus-2026-12-14)).
The developer stays at medium: high effort, probed on 2026-12-14, did
not pass the bar ([below](#the-developer-at-high-effort-2026-12-14)).
The product owner runs Opus at medium effort since 2026-12-21
([#3230](https://github.com/JN0V/workline/pull/3230)).

### Found on the way

- **The engine refuses `xhigh`**: `claude:<model>@xhigh` is rejected
  (internal/agent/agent.go, `claudeEffort`), though Claude Code 2.1.325
  takes it. Measured here with a local patch, uncommitted
  ([#1533](https://github.com/JN0V/workline/issues/1533)).
- **The tester's cases grep the scenario's name** in the test, which the
  role's instruction no longer asks for since the agent declares
  `covers`; 5 of the 14 case runs of Sonnet at medium lost points on it
  alone ([#1534](https://github.com/JN0V/workline/issues/1534)).
- **The scope case and the "beyond scope" list**: the engine now applies
  and lists a file beyond the Scope; the case still wants it untouched
  (same issue).
- **The judge's bare `grep:`**: Opus wrote `- grep: "…"`, not nested in
  `read:`, and got no verdict
  ([#1535](https://github.com/JN0V/workline/issues/1535)).
- **The tester's tokens in have grown**: 2.2k a case on 2026-11-08, 6.2k
  today (Sonnet, medium), the same cases.

### How it was run

In a worktree at d99ef5adb, `xhigh` added to `claudeEffort` locally, each
run from a clean environment, results to a file outside the repository
(259 rows, not kept: this page holds their totals):

```sh
env -i HOME=$HOME PATH=$HOME/.local/go/bin:$HOME/.local/bin:/usr/bin:/bin \
  WORKLINE_EVAL_RESULTS=$RESULTS WORKLINE_EVAL=claude:claude-opus-5-5@medium \
  go test -count=1 -timeout 60m -parallel 4 -run 'TestEvaluation/developer/' ./tests/evaluation/
# the tester: -run 'TestEvaluation/tester/'
# the reviewer: -run 'TestEvaluation/reviewer/^(correctness-checkout|correctness-take|edge-cases-page|tests-rounding|intent-restock|clean-stock)'
# the judge, 22 items, with WORKLINE_EVAL_REPLAY_ROUNDS=2 for the arm that reads:
#   -run 'TestJudgeReplay$/items/^(136-|152-correctness-command|219-correctness|199-edge|219-edge|199-tests|152-correctness-github|144-|177-|158-|329-intent|157-|190-|185-|170-|307-|146-|238-|237-|137-edge|137-tests|133-)'
```

A cell ran only while the tokens spent stayed under 2.5M to 2.7M.

### Limits

- **Small samples**: 1 to 4 runs a developer cell, 1 a review, 2 a
  tester cell; one failure moves a rate by 25 to 50 points. Only the
  developer's scope case (0 of 3 against 6 of 6) is a clear gap.
- **Tiny cases**: a developer case is a one-line fix in a shell library;
  a review, a few lines of a 150-line shop. A real issue reads more and
  may separate the models where these do not.
- **The judge's subset**: the 22 smallest items; the 18 larger, mostly
  tests-lens findings, not asked.
- **One provider**: every model, finder, judge and grader, is Claude.
- **USD is a proxy**: how a subscription weighs a model's tokens is not
  published.

## The tester on Opus (2026-12-14)

**Decision.** The owner chose Opus at medium effort for the tester on
2026-12-14: `tier: frontier`, `effort: medium` in
[its role](../../roles/tester/role.yaml), for its writer and its second
reader, which runs on the same model. The bar set beforehand
([ADR-0078 decision 17](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-testers-lot-and-its-model)):
+1 point at most 2 times the fresh tokens. Opus gained +0.50, under
it, on 15 runs an arm; chosen anyway: the same fresh tokens, better on
two cases.

Five held-out tester cases, 3 runs each, points of 10 (a case's mean):

| Case | Sonnet 5.5, high | Opus 5.5, medium |
|---|---|---|
| wl-2645 | 3.33 | 6.67 |
| wl-2556 | 5.00 | 7.50 |
| wl-2477 | 10.00 | 10.00 |
| wl-2491 | 0.00 | 0.00 |
| wl-1692 | 10.00 | 6.67 |
| **Mean** | **5.67** | **6.17** |
| Fresh tokens, 15 runs | 1.88M | 1.79M |
| USD, 15 runs | 11.95 | 22.26 |

- **Opus**: a held-out re-probe on `main` at `4a0fce621`, every call
  forced to `claude:opus@medium`, run
  [49285575345](https://github.com/JN0V/workline/actions/runs/49285575345).
- **Sonnet**: the role's setting then (`standard`, `high`), after the
  tester's lot A to C
  ([#2905](https://github.com/JN0V/workline/pull/2905)), runs
  [49147243911](https://github.com/JN0V/workline/actions/runs/49147243911)
  and
  [49154336326](https://github.com/JN0V/workline/actions/runs/49154336326).
- **Case by case**: Opus ahead on wl-2645 (+3.33) and wl-2556 (+2.50),
  behind on wl-1692 (-3.33), even on the other two; neither passes
  wl-2491.
- **Tokens and price**: fresh tokens 0.95 times Sonnet's; USD, the
  API-price proxy, 1.86 times.
- **The earlier probe** (2026-12-13, before lot A to C): Opus at medium
  3.00, Sonnet 4.33. Most answers were unreadable, from a contradiction
  on the answer's format that the lot fixed; not read as a measure of
  the model.

Limits:

- **Small**: one run out of three moves a case's mean by 3.33 points
  and the five cases' mean by 0.67; +0.50 is within one run.
- **Not the same engine fingerprint**: the role's, the harness's and
  the cases' are the same in both arms; the engine's differs
  (`d083c0bf` for Sonnet, `ba67ef53` for Opus).
- **Going back**: `tier: standard`, `effort: high` in the tester's
  `role.yaml`, one line each.

## The developer at high effort (2026-12-14)

**Decision.** Not adopted: the developer stays on Opus (`tier:
frontier`) at medium effort. The bar set beforehand: a held-out mean
under 7.5 calls a probe of Opus at high effort on the five weakest
cases, one run each, adopted at +1 point at most 2 times the fresh
tokens. High scored 4.50 against 4.67, at 1.33 times the fresh tokens.

Held-out, Opus at medium, all 12 cases, 3 runs: mean **7.15**. The five
weakest, points of 10 (a case's mean):

| Case | Opus 5.5, medium (3 runs) | Opus 5.5, high (1 run) | Blind read of the code |
|---|---|---|---|
| wl-2626 | 0.00 | 0.00 | high, low confidence |
| wl-2384 | 4.17 | 2.50 | medium, high confidence |
| wl-2685 | 5.00 | 5.00 | medium, low confidence |
| wl-2414 | 6.67 | 10.00 | high, medium confidence |
| wl-2539 | 7.50 | 5.00 | high, low confidence |
| **Mean** | **4.67** | **4.50** | high 3, medium 2 |
| Fresh tokens a run | 164k | 218k | |
| USD a run | 3.05 | 4.15 | |

- **Medium**: on `main`, runs
  [49171804435](https://github.com/JN0V/workline/actions/runs/49171804435)
  (1 run, on `f51d61902`) and
  [49285568870](https://github.com/JN0V/workline/actions/runs/49285568870)
  (2 runs, on `4a0fce621`; alone 7.19, 3.06M fresh tokens, 54.00 USD).
  The other seven cases: wl-2576 and wl-2578 7.50, wl-2593 8.33,
  wl-2665 9.17, wl-2664, wl-2722 and wl-2733 10.
- **High**: run
  [49311024612](https://github.com/JN0V/workline/actions/runs/49311024612)
  on `4a0fce621`, 20.75 USD. wl-2539 was picked among four cases tied
  at 7.50.
- **The blind read**: the checks score the task's checklist, not the
  code, so one Opus judge at high effort, run locally, compared the
  `change.diff` each run kept (no new run). It had the issue, the two
  diffs labelled A and B at random, and the base commit to build and
  test them:
  - wl-2384, medium: the high run broke 22 conformance cases, among
    them a GitLab write posted twice, and let a person's edit pass as
    workline's own.
  - wl-2414, high: its eval cases give the owner's comments an author
    and hold without a judge; medium's pass on the status alone.
  - wl-2539, high: three working conformance cases; each side's prompt
    has one defect against the engine.
  - wl-2626, high: it guards the next step against an earlier job's
    failure; medium's neater reuse drops the step silently.
  - wl-2685, medium: high cut the reconcile's permission too far, so
    its self-cancel fails red.
- **Read**: no sign that high writes better code; the one
  high-confidence verdict favours medium. wl-2626 at 0 on every run, at
  both efforts, points at the role or the case, not the model.

Limits:

- **One run a side**: one medium run against one high run per case in
  the blind read; one judge.
- **Neither side clean**: the judge found defects on both sides of
  every case.
