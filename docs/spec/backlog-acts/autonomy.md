---
type: reference
sources: [internal/line/issue/record/autonomy.go, roles/product-owner/role.yaml, internal/line/issue/record/backlog.go, roles/product-owner/code/productowner.go]
status: draft
checked: cd2e26ebb
verified: agent:claude-code
---
# Autonomy and the numbers it weighs at

Part of [Acts on the backlog](../backlog-acts.md): how far the role goes alone: its level, each kind's mode and the number past which it weighs.

How far the role goes is one setting, `autonomy` (ADR-0038, replacing
ADR-0026's table): `cautious` (the default,
[#3024](https://github.com/JN0V/workline/issues/3024)), `normal` or
`enterprising`, a preset of each kind's mode and number. The settings
below are `normal`'s, which lays nothing over them; `cautious` lays its
own:

```yaml
autonomy: cautious
issues-per-run: 8
proposals-weigh-at: 10                      # issues waiting on a person, then each new proposal weighed; 1 to 100
undone-weigh-at: 3                          # acts of a kind undone across the issues, then each act of it weighed; 1 to 20
next-listed: 5                              # the ready issues the summary lists, the rest counted; 0 to 20
stuck-days: 14                              # an issue waiting on a person longer is said stuck, 1 to 365
changed-needs: false                        # "A changed need"
moved-percent-weigh-at: 20                  # the share of the open issues moved, then each move weighed; 1 to 100
repeated-percent-weigh-at: 90               # an example copying what is above it waits for the role's next read; 1 to 100
acts:
  open: {mode: act, weigh-at: 30}
  sources: {mode: act, weigh-at: 10}
  refine: {mode: act, weigh-at: 5}
  ready: {mode: act, weigh-at: 5}
  ask: {mode: act, weigh-at: 3, rounds: 3, wait: 24h}  # rounds: written to a reporter, or revisions, then a person
  close-duplicate: {mode: act, weigh-at: 3}  # act | propose | off
  milestone: {mode: off, weigh-at: 10}      # off by default, the code kept (ADR-0038)
  order: {mode: off, weigh-at: 10}
  effort: {mode: off, weigh-at: 10}
  kind: {mode: act, weigh-at: 10}           # bug, feature or task (the kind)
  size: {mode: act, weigh-at: 3}            # the tier large, ×2 an issue's size targets (ADR-0064)
  close-obsolete: {mode: off, weigh-at: 3, days: 7, exempt: [pinned, security]}
  close-completed: {mode: act}             # a bug's parent its own test proves fixed; any other parent proposed (ADR-0029)
  split: {mode: off, weigh-at: 2, too-big: act}  # on past an issue's size (`too-big: true`), in too-big's mode, or a person's comment asking it, unless the project set it off (ADR-0064)
  rename: {mode: off, weigh-at: 5}
  depend: {mode: off, weigh-at: 5}
```

- `act`: done. Past `weigh-at` a run the agent, told the number in its
  task, weighs which acts matter most (`weighSays`): one it gives is done,
  said past it (`act-past`); one it leaves, written with `later: <why>`,
  is held for a later run — nothing done nor proposed, no label nor line
  on the issue, its issue read again first and the agent told what it
  left (`Pending.Held`, `LaterSaid`, #430); one it judges a person must
  decide, written with `to-person: <why>`, is proposed with that reason
  (`to-person`). Nothing is cut, held nor put to a person on the number
  alone; the engine's own acts are done as they are due.
- `propose`: proposed on its issue for a person to accept, not done.
- `ask.wait`: how long a question, or a Need or Validation draft, waits
  for a person before the role goes on with its assumption, written under
  the issue's Assumptions ([ADR-0060](../../adr/0060-the-person-is-on-the-loop.md#1-questions-time-out-as-lazy-consensus)):
  a duration (`24h`, `30m`, `2d`), `0` at once, `never` to wait for the
  answer.
- `off`: dropped; a closing off is said on its issue for a person to close
  ([Closing](closing.md)).

With `milestone`, `order` or `effort` on, past a share of the open
issues moved in a run the agent weighs which moves matter most:
`moved-percent-weigh-at` (20, a fifth, by default; rounded up, one at
least), read from the project's settings as any number. Milestones — the
engine's slips included —, priorities and efforts count together, an
issue moved twice once; a move past the share is done as the agent
weighed it, said (`moved-past`), or left with `later`. Milestones are
applied before priorities.

Closing as obsolete, turned on as `act`, announces first, and closes only
on silence and a second judge's yes (ADR-0024). Its `weigh-at` counts
announcements and closings together, the engine's closings first, each
done when due.

## The levels

The other levels change these (role.yaml, `levels`):

| Setting | cautious | normal | enterprising |
|---|---|---|---|
| sources | act 10 | act 10 | act 10 |
| refine | act 5, Need and Validation drafts proposed (`drafts: propose`) | act 5 | act 10 |
| ask | act 2, 2 rounds, waits for the answer (`wait: never`) | act 3, 3 rounds, `wait: 24h` | act 5, 3 rounds, `wait: "0"` |
| ready (the engine's check: Need, Validation, Scope, no draft, or drafts past `wait`) | propose | act 5 | act 10 |
| close-duplicate | propose | act 3 | act 5 |
| kind ([the kind](../../../roles/product-owner/docs/kind.md)) | propose | act 10 | act 20 |
| size ([granting a size](refine-size.md#granting-a-size)) | propose | act 3 | act 5 |
| split past an issue's size (`split.too-big`, [split](split.md#split-on-size)) | propose | act | act |
| close-completed (a bug's parent its test proves fixed, [parent](parent.md)) | propose | act | act |
| effort (off by default; its number once on) | 10 | 10 | 20 |
| undepend | propose; a closed blocker's: the engine's, done | the same | the same |
| open (import) | act 30 | act 30 | act 30 |

`cautious` notes and proposes: the code named, the Scope
written, the Need and Validation drafts proposed on the issue
(`drafts-proposed`) — unless a person's already: agreed to in a reply,
accepted by the label, or proposed to an outsider in a comment.
`normal` completes and moves an evident issue to `ready` alone;
`enterprising` does the same, more a run. The level sets what is done with
what is read, not how much is read.

**Which level**: the role's own `autonomy`, else the project's top-level
`autonomy`, else `cautious` ([ADR-0060](../../adr/0060-the-person-is-on-the-loop.md#3-autonomy-is-a-level-per-role));
the task says which, `role setting`, `project default` or `role default`.

**Precedence**: the level, then a kind the project sets, field by field
(`acts: {rename: {mode: act}}` at `cautious` keeps the role's
`weigh-at`); then the issue: one set aside gets nothing, one where a
person undid that kind gets a proposal (`undone-here`); then a person's
yes on one act (`workline:accepted`), done whatever its mode or number.
A kind undone `undone-weigh-at` times across the issues keeps its mode:
said (`undone-past`), and the agent told to weigh each act of it. The
task given to the agent says what the level means, and lists each kind's
mode, its `weigh-at` and where it comes from — `level` or `setting`
(differs from the level's). It says whose each section is: `(draft)`, the role's draft;
Need and Validation not marked a draft, `(a person's)`; an issue whose
Need, Validation and Scope are there, Need and Validation a person's, not ready and
`ready` not off, is said open to `ready` when evident — the agent judges
it, the engine checks it, and an outsider's is proposed. Its reporter is
said of the project or not. A level the role does
not have, a number that is not a whole number, `changed-needs` not true
or false, `archived` not a list of paths, or `acts.ask.wait` not a
duration, `0` nor `never`, stops the run; a number out of its bounds is
said (`setting-out-of-range`, warn) and run with — as set, or under the
least it needs, that least; a share past 100, 100; a setting the role
does not read, an act's `max` among them, is said by the engine
(`setting-gone`, [config](../../config.md#how-settings-merge)).
