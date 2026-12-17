---
sources: [roles/auditor/role.yaml, roles/auditor/prompts, roles/auditor/code/sample.go, roles/auditor/code/count.go, roles/auditor/code/draw.go#reviewerActs, roles/auditor/code/verdict.go#reader.readAct, roles/auditor/code/verdict.go#apart, internal/line/issue/docmark/docmark.go]
checked: 10dd995f0
verified: agent:claude-code
---
# Auditor

```mermaid
flowchart LR
  when["<b>When</b><br/>once a week<br/>workline sample"]
  role(["Auditor"])
  draws["<b>Draws</b><br/>one act in ten<br/>per role and kind"]
  reads["<b>Re-checks</b><br/>each act against<br/>what it was done on"]
  person["<b>Left to a person</b><br/>the verdicts, agreed<br/>or contested"]
  out["<b>Lands in</b><br/>one issue<br/>a comment a week<br/>a count"]
  when --> role
  role --> draws --> reads --> out
  role --> person
```

For people: what the role does and how to set it. The AI never reads this
file. All roles: [the overview](../../docs/overview.md#the-roles).

**Does**:

- draws, each week, one in ten of every role's acts done alone, per kind:
  the docs whose `checked` the documentalist moved, the product owner's
  acts, the committer's rewrites, the tester's acts, the developer's
  code;
- of the reviewer, draws only the findings a judge kept or dropped on a
  review from before its one reader: what the reader says of a change
  is not drawn;
- asks a judge, one call an act, whether the act holds against what it
  was done on; its question is a file per kind of act, its criteria;
- calls an act false only with a quote of the material that the engine
  finds again, in the whole diff or file, past what the judge is shown
  too (a file past its share named, not shown); else the act is listed
  for a person;
- settles a dispute with a panel of three judges;
- keeps the verdicts and counts them, and opens an issue for a true
  finding the judge dropped.

**Does not**:

- run on an event: no hook nor merge request wakes it, `workline sample`
  does, weekly;
- apply anything: a false `checked` is put back by a merge request a
  person reviews;
- read on a model that acted: its judge is the one set (`--judge`,
  `WORKLINE_JUDGE` or `sample.judge`), moved to another Claude model
  when that one acted; a read by a model that acted, or no judge set,
  leaves the act to a person;
- speak for a person: their 👍 or 👎 on the week's comment is theirs.

## When, what it costs

- **When**: weekly, scheduled by the forge's CI
  ([how to schedule it](../../docs/weekly-sample.md)), or by hand with
  `workline sample`.
- **Outputs**: one issue, a comment a week with its acts numbered, and a
  count rewritten from every week.
- **Without AI**: what is drawn is listed for a person, with no verdict.
- **Cost**: one call an act, a week capped by `ai-max-tokens`
  ([what it costs](../../docs/weekly-sample.md#what-it-costs)).
- **Status**: beta;
  [where it stands](docs/status.md); each try in its pull request.

## Settings

- **Where**: the weekly sample's settings sit under `sample:` in the
  documentalist's `settings` in `.workline/config.yaml`
  ([config reference](../../docs/config.md)).
- **Who reads**: `judge`, an `--ai` value, and `at-least`, the
  independence it must have; `panel`, the three judges of a dispute
  ([who reads](../../docs/weekly-sample.md#who-reads)).
- **Which acts**: `after`, to leave out what was checked before a
  commit ([settings](../../docs/weekly-sample.md#settings)).
- **Cap**: `ai-max-tokens`, the tokens a week may spend
  ([what it costs](../../docs/weekly-sample.md#what-it-costs)).
- **Every key**, and the week and the judge:
  [the weekly sample](../../docs/weekly-sample.md#settings).

## More

- [The weekly sample](../../docs/weekly-sample.md): who reads, what it
  writes, the week's tokens.
- [Where it stands](docs/status.md): the criteria to leave beta, what is
  built, what is missing.
