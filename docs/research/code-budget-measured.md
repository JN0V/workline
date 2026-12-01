# The code budget, measured — net ≤ 0 Go a fix, 11-25 → 11-28

**Question.** What did the code budget of 2026-11-25 (until 1.0, a fix
is net ≤ 0 lines of non-test Go) change in its first four days? Part of
[code or prompt, measured](code-or-prompt-measured.md);
[ADR-0077](../adr/0077-each-decision-where-it-can-be-proven.md)
supersedes the budget.

Read-only, at `origin/main` `0f5e0bb1b`. M measured, J judged by one
reader. No control: releases (v0.91 to v0.93), models and the review
regime changed the same days.

## Before and after (M)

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

[#2216]: https://github.com/JN0V/workline/issues/2216
[#2218]: https://github.com/JN0V/workline/issues/2218
[#2220]: https://github.com/JN0V/workline/issues/2220
[#2222]: https://github.com/JN0V/workline/issues/2222
[#2226]: https://github.com/JN0V/workline/issues/2226
[#2230]: https://github.com/JN0V/workline/issues/2230
[#2289]: https://github.com/JN0V/workline/issues/2289
[#2291]: https://github.com/JN0V/workline/issues/2291
[#2306]: https://github.com/JN0V/workline/issues/2306
[#2337]: https://github.com/JN0V/workline/issues/2337
[#2349]: https://github.com/JN0V/workline/issues/2349
[#2384]: https://github.com/JN0V/workline/issues/2384
[#2390]: https://github.com/JN0V/workline/issues/2390
