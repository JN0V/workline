# Why the roles judge badly

Part 10 of 10 of [the course to V1](../course-to-v1-2026-12.md), kept whole as written on 2026-12-04.
The full diagnosis the maintainer asked for before any plan: why the roles score 5 to 6, what the code preparing inputs cuts, and which sentences the engine writes in a role's place.

**Why workline's roles still score 5–6/10: diagnosis on `origin/main` (147bf70ee, v0.103.0)**

## Conclusions

1. **"The roles judge badly" is half wrong.** In the misses since 11-28, the model's own judgement is a minority cause. More often the role lacked the code, the engine spoke or decided in its place, or the issue asked for something the line cannot do.
2. **The scores are not a measure.** The 12-02 scores (reviewer 5, developer 6, product owner 6, tester 7) come from "a chat analysis, not in the repository" ([#2677](https://github.com/JN0V/workline/issues/2677)). The status pages are dated 11-12 and hold no score. Nobody can currently tell whether a role is at 8.
3. **"Judge on the whole" is right for the reviewer and wrong as a principle.** Your own bench shows one Opus reader with tools beating the prepared-input reviewer. The repository's summary ("equal quality at 1.6–2.8× tokens", "0 of 3") describes a narrower experiment.
4. **No fix since 11-27 was proven on cases it was not written from.** One overshot visibly (`Part of`, below).

## 1. First causes per role, with recent examples

| Role | First cause now | Real example | Should have |
|---|---|---|---|
| **Reviewer** | Lenses look for code defects in the files given. They do not check the issue's contract or the project's rules, and they read in shares. | [#2366](https://github.com/JN0V/workline/issues/2366) (11-28): rounds converged to 0 findings; you sent it back because the try the Verification asked for was never run. [#2685](https://github.com/JN0V/workline/issues/2685) (12-03): only comment-length findings while 10 empty dotfiles sat at the repository root; the run said the intent lens "read a share of the change… not judged on this run". | Hold the merge on the unrun try; flag the stray files. |
| **Developer** | The engine around it, then craft. | [#2721](https://github.com/JN0V/workline/issues/2721) (12-04): five rounds of "fix pushed, tests green" against a block asking for evaluation runs CI cannot do; the line called it "a dispute". [#2645](https://github.com/JN0V/workline/issues/2645): 43 of 63 code pull requests said `Part of`, not `Closes` (your figure, not recounted). | Say in round 1 that it is a person's part. |
| **Tester** | Its call answering an objection has no code; the engine routes by the declared kind. | 12-03/04: 9 of 19 answers were "Lacks code"; [#2661](https://github.com/JN0V/workline/issues/2661) asked for the same four files twice in five minutes. [#2516](https://github.com/JN0V/workline/issues/2516): two weak-test objections got "Sent to the product owner", with no agent call. | Fix the test. |
| **Product owner** | It does not see which comment is the latest, and the engine blocks in its name. | [#2368](https://github.com/JN0V/workline/issues/2368) (12-01): you wrote "partly delivered, not done"; 15 minutes later it proposed "Close it yourself if you agree". [#2392](https://github.com/JN0V/workline/issues/2392) (12-04): "Moved to ready" and "Close it yourself" in one comment; the developer then blocked on person-only files, with 1.4M fresh tokens spent on the issue. | Narrow to what is left; never ready and close together. |

The [#2685](https://github.com/JN0V/workline/issues/2685) dotfiles look like sandbox stubs the engine is meant to remove (`internal/agent/claude.go` has code for exactly that). That is my inference, not checked.

## 2. Inputs cut by the code that prepares them

**What an agent receives** (`internal/agent/claude.go`): the role's prompt plus one `task.md` built by Go code. Tools differ by role:

- **Developer**: full tools including a shell, in a worktree.
- **Tester (writing)**, **documentalist**, **reviewer's verifier**: Read, Glob, Grep on a checkout; no shell, no network.
- **Reviewer lenses** and **product owner**: no tools (`--tools ""`). They see only what the engine picked.
- No agent gets a forge token.

**Reviewer, a real input** (replay of DomoticsCore [#157](https://github.com/JN0V/DomoticsCore/issues/157)'s change, local run of 11-29):
- 10 files, 126.8k characters: lens prompt, commits, the issue, the changed files whole with `+`/`-` marks. Nothing else from the repository.
- Past `code-lines-max` it was split into two calls (40.4k and 10.3k tokens), each told "Do not report as missing what another part may hold".
- On DomoticsCore [#180](https://github.com/JN0V/DomoticsCore/issues/180)'s change the lens proposed a fix in a Wifi publisher file it never received.
- Spec review on [#2392](https://github.com/JN0V/workline/issues/2392): 343 of 8,706 lines of the named files were given (`reviewer.go` 123 of 3,141).

**Product owner, a real input** (DomoticsCore local run dated 2026-10-04, an older engine; the budgets are the same today):
- One call for 8 issues, 86.8k characters, 66.7k tokens, Sonnet medium, 28 s.
- Code found by grepping names in the issue text, with "(560 more lines left out)", "(360…)", "(780…)" and a test file "Left out: the run's code budget is spent".
- The replayed miss: workline [#2094](https://github.com/JN0V/workline/issues/2094) quoted line 461 of a file that now has 405 lines; the picker gave 7 to 35 of them, and the role drafted a Scope "around line 461".

**Why this code exists:** token budgets, agents that originally had no tools, `cmd:` agents that cannot read, deterministic conformance with fake agents, principle 3 ("each role reads only what it needs"), and prompt-injection safety. It was not written for "works without AI".

**Can the role judge on the whole?**

- **Not literally.** Non-test Go is 126.6k lines (4.7 MB, about 1.2M tokens by my estimate); the repository is 19.4 MB. "The whole" can only mean tools to read what it needs.
- **The retraction is real.** The 3/3 against 0/3 rested on 2 calls on one pull request, one with a leading prompt. On the full set, reading recovers the out-of-diff points only: 6 of 34.
- **The "equal at more tokens" result is narrow.** It compared Sonnet lenses with read tools added: level, +55% tokens, kept catches lost.
- **In round 2 both leaders read the repository on Opus.** One free agent with merge standards (`free2`) scored 25.0 of 34 against production's 17.3 (p = 0.012), with no false alarm on clean changes, 16k fresh tokens against 44k, and 22–28 s against 45–50 s.
- **You shipped the other leader** (`hso`: lenses, then a verifier), which keeps all the preparation code and adds a stage.
- **Other roles:** the documentalist reading fixed 17 of 21 against 9, held out. The product owner reading got 18/18 on absent code against 14/18, not significant, at 6.1k fresh tokens against 1.3k.
- **Caveat:** every one of these gains is in-sample.

**Right design:** the engine supplies what only it knows (the change, the issue, the comments with the latest marked, the bounds) and a read-only checkout. One strong reader per decision. The engine keeps the guards: write fences, no shell, no token, quotes re-found. Do not delete pickers by principle; replace one when a held-out measure says so.

## 3. Sentences the engine writes in place of the role

These are fixed Go strings posted as a role's reason.

**How many:**
- About 1,100–1,300 person-visible templates (±30%, a grep-based sweep).
- About 100–150 of them state a judgement or a reason derived from a heuristic (a missing heading, an empty answer, a regexp, a round count).
- Most are in `internal/line`, `internal/engine`, `internal/backlog` and `roles/tester/code`.

**Examples:**
- `internal/line/states.go:466`: "…drafted nothing… a person completes it, or names the files". Seven of 16 issues blocked this way had their Need as text on top ([#2554](https://github.com/JN0V/workline/issues/2554)); the agent was right to draft nothing.
- [#2551](https://github.com/JN0V/workline/issues/2551) (12-03): the same sentence although the Scope named the files. The real hold was "Spec review not asked, over budget".
- [#2317](https://github.com/JN0V/workline/issues/2317): "left it lacking Need" on a body opening with "**Need:**".
- `roles/tester/code/objection.go:655`: "Sent to the product owner: the need itself is theirs". Four of 4 such objections were about test strength ([#2678](https://github.com/JN0V/workline/issues/2678)).
- `roles/developer/code/pullrequest.go`: `Closes` or `Part of` is decided by a regexp on "not done". This was the 11-27 fix for `Closes` over a gap; it then produced the 43 of 63.

**Why it hurts:** the person gets a wrong reason and a wrong next step, the role's correct silence becomes a block (57 of 149 open issues were blocked on 12-02), and tokens loop.

## 4. What else limits the scores

- **Shipped is not what was measured.** The tester's second reader scored 17, 18, 16 of 22 on Opus. It shipped on Sonnet with no score of that kind, and 1 of 6 reader answers was lost to a format error. The verifier went from shadow to blocking on two days of shadow; [#2577](https://github.com/JN0V/workline/issues/2577) says "Not tried: a real agent".
- **Same model checks itself.** The developer and the verifier both run on Opus, and the verifier can now drop findings. The lens judge has an other-model rule; I found none for the verifier. Its effect is unmeasured.
- **Prompt by accretion.** The product owner's instruction is 4,666 words and was edited 65 times in ten weeks. One clause moved a case from 6/6 to 0/6. One call judges 8 issues.
- **Issues are inputs too.** A Scope with a "Guessed:" line ([#2677](https://github.com/JN0V/workline/issues/2677)) led to [#2706](https://github.com/JN0V/workline/issues/2706) being sent back. A Verification asking for a proof CI cannot run ([#2583](https://github.com/JN0V/workline/issues/2583)) led to [#2721](https://github.com/JN0V/workline/issues/2721)'s five rounds.
- **No feedback loop.** The weekly sample is parked ([#155](https://github.com/JN0V/workline/issues/155)). 33 of 108 code pull requests since 11-28 were sent back (pattern-classified), and none becomes a test case automatically.
- **Small sets.** The reviewer has 15 miss cases and 4 clean ones, one of them defective. Three runs cannot see a gap under 11–14 points of 102.
- **Recall is unknowable.** 36 of 69 merged pull requests had no owner comment.

## 5. What would raise each role, ranked

1. **Build the instrument (low cost, a precondition).** Freeze every owner send-back and correction after a cut date as held-out replay cases, never read when writing prompts. Publish per role the weekly send-back rate and the replay score by meaning, at production settings, with at least 6 runs.
2. **Remove the engine's judgement sentences (0 tokens, large for the product owner and the developer).** Each says the mechanical fact only, or asks the role. Start with the five that block or route: "drafted nothing", "lacks Need", "Sent to the product owner", "dispute", `Part of`.
3. **Reviewer:** run `free2` against today's lenses-plus-verifier on the held-out set and keep the simpler one if level. Put the verifier on a different model from the author.
4. **Tester:** give the objection-answer call the read checkout. Run the second reader on Opus, or re-measure it on Sonnet.
5. **Product owner:** one issue per call with read tools, the latest person comment marked, and the prompt split by task.
6. **Developer:** route the asks it cannot do ([#2573](https://github.com/JN0V/workline/issues/2573)) and let CI run the evaluation cases ([#2551](https://github.com/JN0V/workline/issues/2551)). Re-measure the checklist held out.
7. **Assistant-written issues:** their Verification holds only what CI can run.

## Where I am unsure

- The recent examples are almost all from workline itself. The other two repositories have 7 line pull requests since 11-28 and no owner review.
- I did not recount the sentence totals, the 33 send-backs or the 43 of 63.
- The size of the same-model effect and the product owner's 8-issues-per-call effect are untested.
- Whether the verifier, acting since 12-03, improves recall is too early to tell.

---

Previous: [The four roles scored, 2026-12-04](09-scores-2026-12-04.md) · [Index](../course-to-v1-2026-12.md)
