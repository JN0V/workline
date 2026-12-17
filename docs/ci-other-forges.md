---
sources:
  - internal/forge/local.go#Local
  - internal/forge/forge.go#Open
checked: df9dc1461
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
spoken natively: [install/github.md](install/github.md), [ci-gitlab.md](ci-gitlab.md).

## Gitea, Forgejo, Codeberg…

- **Not spoken**: the forge plugged by a command (`forge: cmd:<command>`)
  was removed
  ([ADR-0078 §10](adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#10-forgejo-removed));
  a command that reads or writes the forge refuses a configuration
  that still names it, with what to set instead.
- **On your machine** the roles still run with `forge: local`, below.

## No forge

- **`forge: local`** keeps issues and merge requests in the clone:
  [workline with no forge](no-forge.md).
