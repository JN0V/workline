# What the method does today: review, loop, step back (v7.2.0)

The sources of [the adversarial review loop](../adversarial-review-loop-2026-12.md),
read on 2026-12-06.

## Sources

- [`bmad-code-org/BMAD-METHOD`](https://github.com/bmad-code-org/BMAD-METHOD/tree/v7.2.0)
  at tag v7.2.0 (commit `c978bf8`, released 2026-12-04, also `main`
  that day), the review entries of its
  [changelog](https://github.com/bmad-code-org/BMAD-METHOD/blob/v7.2.0/CHANGELOG.md)
  back to v6.2.2, and its docs page
  [Review a change](https://docs.bmad-method.org/build/review-a-change/)
  (no version shown on the page).
- [`bmad-loop`](https://github.com/bmad-code-org/bmad-loop) at `main`
  (`cee0369`, 2026-12-06), its README and escalations guide.
- The test architecture module's
  [releases](https://github.com/bmad-code-org/bmad-method-test-architecture-enterprise/releases),
  v4.10.3 of 2026-12-04, notes only.

## The review

Files under
[`skills/method/bmad-code-review/`](https://github.com/bmad-code-org/BMAD-METHOD/tree/v7.2.0/skills/method/bmad-code-review).

- **Two depths.** `quick`: one context-free reviewer given the ticket,
  the plan, the project's rules and the diff. `thorough`: four lenses
  at once, each a fresh subagent: Blind Hunter (the diff alone, a floor
  of findings from its size, 10 at most), Edge Case Hunter,
  Verification Gap Reviewer, Intent Alignment Auditor (which reading of
  the intent the diff implements; descriptive only).
- **Lenses never grade**: "no severity, priority, or ranking". They
  only read; no build, no test.
- **Triage, one finding at a time** (`step-03-triage.md`):
  - **Verify the claim first**: can the behaviour occur at the cited
    line, can the program reach that state? "A finding that says 'this
    throws when X' is only real if you can show that X happens."
    Nothing about severity enters here.
  - **Then grade** by "what would a single occurrence of the bad
    outcome do". `high`: data loss, a security exposure, a silently
    wrong result, a path broken with no workaround. `medium`: broken,
    but noticed and worked around, or limited in reach. `low`: cosmetic.
  - **Not by** how rare, how hard to fix, or whether it predates the
    change. A developer-only problem names where it will hurt, or it is
    `low` at most.
  - **`false`** is rejected with what disproves it; **`maybe-false`**
    says what would settle it. A `low` is rejected when rarely met and
    its fix adds complexity.
  - **Never judge B by its likeness to A**; group by root cause only
    after every finding has its verdict.
- **Routes**: `patch` (one unambiguous fix), `decision_needed`
  (options and a recommendation, never guessed, even with nobody
  there), `defer` (predates the change, written to a ledger; a defect
  the change brings is never deferred).
- **Output**: a triage file, every raw finding with its verdict,
  evidence and route; the rejected ones kept, with their reason.
- **Done**: zero findings left is "clean", unless a lens failed. It
  never marks a ticket done: a build stops at `built`, a person says
  done.

## The loop

- **Inside an unattended build**
  ([`bmad-build-auto/step-04-review.md`](https://github.com/bmad-code-org/BMAD-METHOD/blob/v7.2.0/skills/method/bmad-build-auto/step-04-review.md)),
  findings route in cascade:
  - `intent_gap`: the attempt saved as a patch, the code reverted,
    halt `blocked`, the open questions listed.
  - `bad_plan`: the plan amended, the code derived again, the review
    run again. A counter goes up; past 5, halt `blocked`: "review
    repair loop exceeded 5 iterations (non-convergence)".
  - `patch`: fixed by the same implementer, the verification commands
    run again. No new review of the patches in that run.
- **A finding seen before** at the same place with the same claim keeps
  its verdict (`carried`); it is not verified, patched or deferred
  again.
- **A second review is a count, not a judgement**: after a first pass,
  recommended when a `high` was patched or two `medium`; after a
  follow-up, only when a `high` was patched, "otherwise the work has
  converged; patch volume is never grounds".
- **For a person**, the docs: "Stop running extra passes once findings
  narrow to low-value exotic edge cases. If a third review pass still
  uncovers serious problems, the real issue usually sits upstream in
  weak design or unclear requirements."
- **The loop runner** (`bmad-loop`, plain code, no model in control):
  2 development attempts and 3 review cycles by default, then the story
  is deferred and the run goes on. `CRITICAL` survives there only, as
  the name of an escalation that pauses for a person.

## The step back

- **After non-convergence**: "a person builds the ticket" in the
  interactive build. After an intent gap: the person answers, the
  product owner agent writes the answer into the ticket, the saved
  patch is applied if its reading was right.
- **Replanning** is the product owner agent's: map what the change
  touches, re-slice the tickets not started, never rewrite a built
  plan, record the reason.
- **The retrospective** is per finished epic, from the record it left
  (plans, triage logs, diffs). "An invented root cause […] is not a
  finding."
- **Five whys**: a row of the elicitation methods' list, run when a
  person names it. No step loads it when work loops.

## Other roles, what changed since September

- **Product owner** (v7.0.0): one agent replaces the spec, sprint
  planning, epics and course-correction skills; tickets at four levels;
  since v7.2.0 requirements in fixed sentence patterns with ids carried
  verbatim to the review and the tests, and a script that audits their
  coverage.
- **Developer** (v7.0.0): one agent over the builds, the review and the
  retrospective; the review depth a setting, `quick` by default in a
  build.
- **Tests**: the build writes unit tests; a separate skill adds
  end-to-end tests to work that already works. The verification-gap
  lens files a gap only when it names a regression no test would
  catch, and its gaps skip triage's check. The test architecture
  module was read in its release notes only.

---

Back: [the conclusions, the gaps and the options](../adversarial-review-loop-2026-12.md)
