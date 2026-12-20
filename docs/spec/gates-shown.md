---
sources:
  - cmd/workline/report/report.go#gateItem
  - cmd/workline/report/report.go#Item.level
  - cmd/workline/report/report.go#Item.rule
  - cmd/workline/report/report.go#Item.fingerprint
  - cmd/workline/report/report.go#CodeQuality
  - cmd/workline/report/report.go#ForCodeScanning
  - cmd/workline/report/report.go#maxAnnotations
  - cmd/workline/report/gates.go#placesShown
  - cmd/workline/report/gates.go#Gates
  - cmd/workline/report/gates.go#GatesShown.note
  - cmd/workline/report/gates.go#GatesShown.Comment
  - cmd/workline/report/gates.go#inRepo
  - cmd/workline/report/gates.go#inert
  - internal/forge/annotate.go#GatesCheck
  - internal/forge/annotate.go#GatesMarker
  - internal/forge/annotate.go#GatesBlock
  - internal/forge/forge.go#Marker
  - internal/forge/annotate.go#annotationsPerCall
  - internal/line/landing/annotate.go#ShowGates
  - cmd/workline/apply.go#showGates
  - cmd/workline/apply.go#gatesShown
  - cmd/workline/apply.go#fromMergeRequest
  - defaults/ci/github/workline-apply.yml#jobs.apply
  - defaults/ci/gitlab/workline.gitlab-ci.yml#workline:apply
  - internal/line/states/localreview.go#localLines
checked: e2e165c2d
verified: agent:claude-code
---
# Gates — the new findings shown on a merge request

What [gates.md](gates.md#shown-on-the-merge-request) says in short: where
the findings a change adds go, and how
([ADR-0049](../adr/0049-the-inspector-judges-the-new-findings-of-the-projects-tools.md),
[ADR-0047](../adr/0047-findings-on-a-merge-request-open-no-conversation.md)).

## A gate step, and the gates alone

[A gate step's result, and the gates alone](gates-alone.md):

- **What a gate step holds**: on a merge request, each check's count
  and each new finding, named by a fingerprint holding no line number.
- **The gates alone** (`--gates-only`), in a job with no write token;
  the proposing job reads their verdicts (`--gates-from`).

## Where they go

- **GitLab, Code Quality** (`--code-quality`): each new finding, its
  `check_name` `gate:<gate>/<check>/<rule>`, its severity the tool's
  level (`error` major, `warning` minor, `note` info), its fingerprint
  the one above. GitLab compares the report with the target branch's.
- **A check and one comment** (`apply --gates <file>
  --from-merge-request <n> --head <sha>`), in the job holding the write
  token and no AI key (GitHub's workline-apply.yml, GitLab's
  `workline:apply`); on the local forge, the reconciler, after the
  merge-request line it runs (`states.ShowGates`):
  - on GitHub, the annotations of the check `workline gates` on the
    head judged, fifty a call, 500 at most, the rest counted; a forge
    that takes no check gets the comment alone;
  - one summary comment (`<!-- workline:sticky=gates/summary -->`),
    edited on each push: a row per check, a line per rule with its first
    three places, as many rules as the reviewer's `findings-weigh-at`. On
    the developer's pull request, it wakes a review round, which asks
    each line ([the review loop](../../roles/developer/docs/review-loop.md#a-round)).
    When a gate blocked the head judged, it holds
    `<!-- workline:gates-block head=<sha> -->`: on a forge that keeps no
    verdict (GitLab), the issue's wait reads the block there
    (`states.blockedWaits`).
- **Never code scanning** on a merge request: `--sarif` leaves the gates'
  findings out, and the inspector's triage of them.
- **Nothing to say**: with no new finding and every check passing, no
  check is written; the comment is only edited where an earlier push
  left one.
- **A check with `fix`**: its findings are one line of the comment, the
  command with them, and no annotation.

## The run's data

- **Its places** must be inside the repository; its texts are cut and
  their mentions defused.
- **The merge request it names** must have the head judged as its head,
  else nothing is shown (`moved-on`).
- **Said, never an error**: `gates-shown`, `gates-not-shown` (a refused
  check, a comment not written), `moved-on`.
