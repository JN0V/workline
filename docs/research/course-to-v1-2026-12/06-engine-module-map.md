# The engine's module map

Part 6 of 10 of [the course to V1](../course-to-v1-2026-12.md), kept whole as written on 2026-12-04.
A map of every package, its size and its job, asked because the maintainer doubted the decomposition.

Workline's engine has about 126,600 non-test Go lines on origin/main. Roles code is the biggest share at 45,306 lines, then engine + agents (17,699), forge (15,390) and backlog (12,728). Each package's sentence comes from its package comment; "Uses most" counts that package's import lines.

### 1. Entry & machine setup (7,434): the CLI and getting a machine ready
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| cmd/workline | 3,929 | The `workline` command; 3,395 lines sit in main.go alone. | routing, role, forge, work |
| internal/doctor | 2,000 | Says what's missing on the machine or repo and the command that fixes it; changes nothing. | role, routing, forge, steer |
| internal/hooks | 864 | Installs the global git hooks and passes control on to any hooks set up before. | review, gitrange |
| internal/setup | 289 | Asks questions to set up hooks, the agent and tools. | tools, hooks, forge |
| internal/review | 171 | Shows a person a proposal (browser page or terminal) to accept or refuse. | none |
| internal/tools | 98 | Knows the outside programs workline calls and how to install each. | none |
| internal/rolefs | 83 | Unpacks the built-in roles to a cache folder. | none |

### 2. Clock, tick & watchers (1,526): what is due now and where the line drifts, no AI
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| internal/wake | 893 | After a merge, reports where the line may be drifting; never blocks. | stall, forge |
| internal/tick | 457 | Says which line jobs are due now. | routing, line, forge, engine |
| internal/stall | 138 | Finds open pull requests that have stood still too long. | forge, clock |
| internal/clock | 38 | The single place the line reads the time, so the simulator can control it. | none |

### 3. Line state & routing (10,600): moving an issue through the states
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| internal/line | 8,847 | Runs the steps routing names for an event, in order, plus their handoffs. | forge, routing, verdict, backlog |
| internal/routing | 926 | Reads which roles and gates run on which event and which handoffs are allowed; decides nothing. | stall, role |
| internal/work | 827 | Work items kept as files, for projects without a forge. | pathglob, verdict, forge |

### 4. Backlog acts (12,728): what happens to the roles' acts on issues
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| internal/backlog | 11,843 | Checks each act on an issue against the code and the forge, then does it, asks a person, or drops it. | forge, work, scale, verdict |
| internal/scale | 885 | Reads priority and effort levels by name, from one table. | none |

### 5. Engine runner & agents (17,699): one role, run once
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| internal/engine | 13,291 | Runs one role once: check, prepare, propose, judge, apply. | forge, verdict, backlog, role |
| internal/agent | 2,073 | Gives the role's question to a coding agent and collects its proposals. | role, intent, work, scale |
| internal/role | 1,075 | Loads a role's contract (role.yaml) and the project's settings for it. | packs, testdef |
| internal/contract | 484 | Registry where a role's built-in steps sign up, so the engine never imports a role. | verdict, judgemark, docmark |
| internal/intent | 428 | Reads an agent's proposals and checks them against the fixed list of allowed ones. | none |
| internal/judge | 224 | Asks a separate agent one yes/no question about a role's output. | role, judgemark, agent |
| internal/whys | 124 | Checks the shape of a "five whys" note. | none |

### 6. Forge adapters & output (15,390)
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| internal/forge | 13,457 | Writes to GitHub, GitLab, local or fake forges; every write can safely be repeated. | clock, steer, pathglob |
| internal/report | 1,653 | Writes findings as SARIF, GitLab Code Quality or check annotations. | line, verdict, gate, forge |
| internal/release | 280 | Says what a project's releases are. | pathglob |

### 7. Guards & code analysis (4,735): fixed checks, no model
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| internal/linters | 1,525 | Detects a repo's languages and which linters it has or lacks. | none |
| internal/gate | 1,401 | Runs gate checks against thresholds set in advance; on a merge request, counts only new findings. | linters, role, pathglob |
| internal/codenav | 828 | Finds the functions in a file without building it. | packs |
| internal/packs | 503 | Language packs as YAML data. | none |
| internal/steer | 382 | Files that never auto-merge or that the developer may not touch. | none |
| internal/pathglob | 60 | Path matching with `*` and `**`. | none |
| internal/gitrange | 36 | Parses the commit range a run is given. | none |

### 8. Shared role vocabulary, internal/kit/* (5,532)
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| internal/kit/codepick | 2,367 | Gives a role the code an issue names, in any language. | codenav, packs |
| internal/kit/devmark | 1,209 | What the developer leaves on the forge that others read. | forge, work |
| internal/kit/{verdict, testmark, commitmsg, inspectmark, testdef, docmark, reviewmark, worktree, judgemark} | 1,956 | Each is one role's marks (or the verdict, git worktrees, the test-file definition), shared so roles never import each other. | forge, pathglob |

### 9. Roles code, roles/*/code (45,306)
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| documentalist | 13,861 | Finds docs made suspect by a source change, hygiene checks, and judges the doc patches. | docmark, verdict, intent, forge |
| tester | 10,044 | Checks that need no agent, chiefly proving each new test fails on the base first. | verdict, intent, forge, work |
| reviewer | 9,259 | Fixed review rules and lenses, re-finds quotes, reads the judge's answers, sets the verdict. | verdict, forge, reviewmark, backlog |
| developer | 7,459 | Takes a ready issue to a pull request: pick, bounds, proof, PR. | devmark, intent, forge, verdict |
| product-owner | 2,970 | Lists open issues for the agent; its acts are applied through backlog. | forge, backlog, work |
| inspector | 895 | Has the agent sort the gates' findings; never changes the verdict. | inspectmark, gate |
| committer | 802 | Commit identity, secret and message checks. | verdict, commitmsg, gitrange |

(roles/builtin.go adds the other 16 lines.)

### 10. Sample & test support (5,657)
| Path | Lines | Responsibility | Uses most |
|---|---|---|---|
| internal/sample | 4,271 | Weekly random sample of each role's acts; a separate judge re-reads the docs. | forge, backlog, verdict, engine |
| tests | 1,386 | Simulator and conformance fixtures plus evaluation tools; the test logic is in the 642 `_test.go` files, not counted. | agent |

### Overlaps and unclear lines
1. **Scheduling and watching are split across packages.** `internal/tick` imports `internal/line`, whose `line/tick.go` holds "What `workline tick` asks the line". `internal/wake` relies on `forge/wake.go` ("a forge the wake script reads").
2. **Lost checks ([#1719](https://github.com/JN0V/workline/issues/1719)) are handled twice.** `internal/line/lostchecks.go` detects them and `internal/engine/lostchecks.go` (`BringChecksBack`) re-pushes, so the work is split across line and engine. Merge policy is also spread between `engine/merge.go` and `kit/devmark` ("what the merge policy reads").
3. **Release hold and "review" are scattered.** Release hold sits in `line/hold.go`, `forge/hold.go` and `internal/release`. "Review" means four things: `internal/review` (a person accepts a proposal), `roles/reviewer`, `engine/review.go` and `forge/review.go`.

---

Previous: [Four questions: the cut, skills, scope, a real repository](05-four-questions.md) · [Index](../course-to-v1-2026-12.md) · Next: [Structure and consolidation](07-structure-and-consolidation.md)
