---
sources:
  - cmd/workline/main.go#routeCmd
  - internal/line/states.go#ReconcileEvent
checked: 3f432ab14
verified: agent:claude-code
---
# workline route reconcile

Part of [the commands that do the work](commands-work.md).

The line of states' safety net
([the reconciler](spec/routing.md#the-reconciler)): every open issue's
step due that no event started, run.

- **Due**: the role its state wakes is routed on `issue`, and the line's
  record on it does not hold that state, body and labelling yet.
- **`--ai`**, `--open-merge-request`, `--forge`: as for each step;
  on a forge, `--open-merge-request` is the default, as for `route issue`.
- **At most `reconcile-max`** steps a run (3); `--input reconcile=list`
  names them and starts none.
- **Priority 1 first, then the one waiting longest**, so a new issue never waits behind
  old ones run after run
  ([the reconciler](spec/routing.md#the-reconciler)).
- **`--input room=true`**, with `reconcile=list`: only the issues whose
  next state has room again. GitLab's apply job passes it after a move;
  on GitHub, the next reconcile starts them.
- **Room first**: a step whose next state is at its limit waits, said
  once on its issue; one priority-1 issue at a time passes a full Ready
  ([room in the next state](spec/routing.md#room-in-the-next-state)).
- **Blocked, read again**: news on a blocked issue wakes the product
  owner, else every `revisit` days (7)
  ([blocked, read again](spec/routing.md#blocked-read-again)).
- **A parent**: a part closed, or a person's yes, wakes the product
  owner on it with no agent, even with no state label
  ([a parent, told as its parts close](spec/routing.md#a-parent-told-as-its-parts-close)).
- **Stale**: an issue past its state's age limit whose Scope names what
  the code no longer holds goes back to refine
  ([staleness](spec/routing.md#staleness)).
- **The developer's rounds**: a round due on its open pull requests that
  no event started, counted in `reconcile-max`.
- **The tester's answers**: a Draft an objection waits on, listed for
  its answer.
- **Checks GitHub lost**: a developer's pull request whose head has no
  check of the project's 15 minutes after its push gets its branch
  merged with its base, pushed as the App, so its checks run.
- **Runs the API quota killed**: a failed run of the line's own
  workflows (GitHub: `workline-apply.yml`, `workline-develop.yml`;
  GitLab: a pipeline whose failed jobs are all `workline:` ones) in the
  last 24 hours, ended in an hour of the quota that is over, the budget
  not low now, gets its failed jobs run again, once. Its log is not
  read: a run that failed for another reason in such an hour may also
  be run again, once. The budget low, it waits for the next reconcile,
  after the reset. Before the re-run, a comment carrying
  `<!-- workline:rerun <run id> -->` goes on its pull request, or its
  issue: the record that it was run again. Failed once more, or its
  pull request's head moved, it is given up, said once there, naming the
  quota (`<!-- workline:rerun-gave-up <run id> -->`). A run with
  neither (the reconciler's own) is run again on its first attempt
  only, and said in the summary. With `reconcile=list`, only when
  `--input rerun=true` asks it, as GitLab's `workline:reconcile` does;
  `--input rerun=only` does that alone, as GitHub's job `quota-rerun`
  in `workline-develop.yml`, beside the reconciler's (it needs
  `actions`, `issues` and `pull-requests: write`); a list without it
  writes nothing.
- **Run twice in a row**, the second does nothing more.
