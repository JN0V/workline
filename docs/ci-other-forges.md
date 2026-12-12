---
sources:
  - internal/forge/local.go#Local
  - internal/forge/forge.go#Open
checked: ef41790cb
judged: cd97f28
verified: agent:claude-code
---
# workline on another forge, or none

```mermaid
%%{init: {"flowchart": {"wrappingWidth": 400}}}%%
flowchart LR
  subgraph local["No forge: no CI"]
    machine["<b>Your machine</b><br/>gardening, the sample"] --> files[".git/workline/<br/>local branches"]
  end
```

What the jobs are, on every forge: [ci.md](ci.md). GitHub and GitLab are
spoken natively: [ci-github.md](ci-github.md), [ci-gitlab.md](ci-gitlab.md).

## Gitea, Forgejo, Codeberg…

- **Not spoken**: the forge plugged by a command (`forge: cmd:<command>`)
  was removed
  ([ADR-0078 §10](adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#10-forgejo-removed));
  a configuration that still names it is refused, with what to set
  instead.
- **On your machine** the roles still run with `forge: local`, below.

## No forge

- **`forge: local`** keeps issues and merge requests in the clone:
  [workline with no forge](no-forge.md).
