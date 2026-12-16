---
sources: [roles/reviewer/role.yaml#events, roles/reviewer/role.yaml#apart, roles/reviewer/role.yaml#duties, roles/reviewer/role.yaml#part-intentions, roles/reviewer/role.yaml#settings, roles/reviewer/role.yaml#model, cmd/workline/review.go#reviewCmd, internal/machine/adopt/adopt.go#AddReviewer, roles/reviewer/code/reviewer.go#settings, roles/reviewer/code/reviewer.go#ahead, defaults/ci/gitlab/workline.gitlab-ci.yml#workline:propose.script]
checked: 10dd995f0
verified: agent:claude-code
---
# Reviewer — outputs and cost

Part of [the reviewer](../README.md): what a run writes, what it costs, and what it does with no AI.

## Outputs

- **Outputs**: on a machine, the findings and `out/review.json` for your
  agent to fix; on a merge request, one summary comment edited each run,
  holding the reader's points, the rules' findings each as a comment on
  its line in the forge's own review ([more](lines.md)), and the findings for GitHub's code scanning or
  GitLab's Code Quality (`--sarif`, `--code-quality`).

## Cost

- **A change**: one call of the reader, on the frontier tier, 20 minutes
  at most, asked once a run ([the reader](verifier.md)):
  - on a machine, and on a merge request at each head bringing code it
    has not read: it reads the whole change, and, with `claude`, the
    repository at its head as it needs;
  - none on a draft, nor on a head with no new code, but to read again
    a point it holds from an earlier head: after new commits wherever
    it runs; with none (a rebase), on a merge request the reviewer
    writes to.
- **A spec**: one call for its lenses, together by default
  (`lenses-together`); a judge's call for each
  important finding ([a spec](spec.md)).
- **Capped** at 300000 tokens a run (`ai-max-tokens`) and by the `*-max`
  [settings](settings.md#caps); each call's tokens are said in the run.

## Without AI

- **Without AI**: the rules alone; the change is left for a person
  (`not-reviewed`, [more](verdict.md#8-the-verdict-and-what-goes-wrong)).
