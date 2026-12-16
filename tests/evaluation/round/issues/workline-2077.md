---
title: "bug(doctor): warns pull_request_target is blocked when an event policy allows it"
kind: bug
source: https://github.com/JN0V/workline/issues/2077 (the body the tester read on 2026-11-25, less its check on a live forge, which a round's local forge cannot do)
---
## Who it hurts

A person who runs `workline doctor` on a public repository whose Actions event policy already allows `pull_request_target`. The warning sends them to fix what is fixed, and they cannot make it go away.

## Need

A person who runs `workline doctor` on a public repository whose Actions event policy already allows `pull_request_target` needs no false warning, so they are not sent to fix what is already fixed.

## Steps to reproduce

1. Use a public repository with an active Actions event policy allowing `pull_request_target` for `workline-bounds.yml` and `workline-merge.yml`: JN0V/DomoticsCore (policy 17081) or JN0V/TraceGlass (policy 17077).
2. Run `workline doctor` (v0.88.1).

## Validation

- **Policy allows it:** Given a public repository with an active event policy allowing `pull_request_target` for `workline-bounds.yml` and `workline-merge.yml`, When I run `workline doctor`, Then it prints no `pull_request_target` warning.
- **No policy:** Given a public repository with no policy covering those files, When I run `workline doctor`, Then it still warns that `pull_request_target` is blocked.

## Expected

No `pull_request_target` warning: an active policy covers both files.

## Actual

doctor warns that `pull_request_target` is blocked for these files.

## Version

workline v0.88.1.

---

## Verification

- A test where the list endpoint returns a policy with no `conditions` and the policy's own read returns its file targets: no warning.

## Scope

- `internal/doctor/event_policy.go`: it reads `repos/{owner}/{repo}/actions/policies?per_page=100`; that list carries no file targets (`conditions.workflow_path`), so `coveringEventPolicies` finds no policy covering the files.
- Read each listed policy by its id for its conditions and rules, then judge as now.
- Update `internal/doctor/event_policy_api_test.go`.

## Assumptions

- Assumption taken on 2026-11-25, the Need and Validation drafts unanswered after 24 h: written as the role drafted it, for a person to correct.
- Assumption taken on 2026-11-25, the Need and Validation drafts unanswered after 24 h: written as the role drafted it, for a person to correct.
