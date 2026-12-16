---
sources:
  - roles/product-owner/role.yaml#settings.issues-per-run
  - roles/product-owner/role.yaml#settings.autonomy
  - roles/product-owner/role.yaml#settings.acts
  - roles/product-owner/role.yaml#levels
  - defaults/ci/github/issue-form-need.yml#name
  - defaults/routing.yaml#fail-fast
checked: 10dd995f0
verified: agent:claude-code
---
# The product owner in CI

Part of [setting up workline in CI](ci.md).

To keep the backlog too, add it to the schedule line; gardening then
runs it after the documentalist, even when the documentalist blocks: the
job fails all the same.

```yaml
routing:
  events:
    schedule: [documentalist, product-owner]
roles:
  product-owner:
    settings:
      issues-per-run: 8        # issues read a night
      # autonomy: normal       # it completes and readies issues alone; unset, cautious: it proposes
      # acts:
      #   close-duplicate: {mode: propose}   # at normal, a person still closes duplicates
```

What it does, its acts and settings: [its page](../roles/product-owner/README.md).
In short:

- what it proposes goes on each issue: the label `workline:proposed`
  (GitLab: `workline::proposed`) and its one comment there; a saved
  filter on the label is what waits on you; the night's summary is in
  the job's summary;
- by default it proposes: its Need and Validation drafts, `ready` and a
  closing wait on your yes; the label `workline:accepted`, on one issue
  or many from the list, is that yes: done at the next run, with no
  agent; a comment asks it to revise;
- at `autonomy: normal` it writes its drafts, labelled `workline:draft`,
  and readies an evident issue alone ([autonomy](autonomy.md));
- an outsider's issue gets the sections proposed in a comment; the same
  label agrees for the project, and a reply `agreed`, by its reporter or a
  person of the project, has them written; it asks again only after an
  answer, twice at most, three times past `cautious`
  ([its settings](../roles/product-owner/docs/settings.md#each-kind-of-act));
  at `normal`, past its wait, it goes on, its assumption written;
- an issue form with the sections an issue holds,
  [defaults/ci/github/issue-form-need.yml](../defaults/ci/github/issue-form-need.yml), copied
  to `.github/ISSUE_TEMPLATE/need.yml`, has a person's issue arrive with
  them written;
- its acts turned on (off by default), it also splits, renames, orders
  and says what an issue waits on: a person's title, priority or link is
  kept ([its settings](../roles/product-owner/docs/settings.md#off-by-default)).
