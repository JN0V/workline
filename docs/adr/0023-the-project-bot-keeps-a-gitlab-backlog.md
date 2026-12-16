# ADR-0023: On GitLab, the project's bot keeps the backlog; Planner and above are of the project

- **Status:** accepted
- **Date:** 2026-10-05
- **Builds on:** ADR-0016 (writes go where the project lives), ADR-0018
  (an outsider's issue is theirs), ADR-0021 (the conversation with the
  reporter), ADR-0022 (a split's children are GitLab tasks); principles 6,
  12, 14

## Context

The product owner wrote to GitLab with whatever token it found, and took
every reporter there for an outsider — GitLab's issue says nothing of its
author's access, where GitHub's says `author_association`. So on GitLab
every refine became a comment to the reporter, and a split, a rename or a
move to ready only a proposal ([roles/product-owner/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/product-owner/docs/tried.md), 2026-10-05).
docs/research/ci-and-forge.md ("A bot writing GitLab issues from CI")
found: CI's job token reaches neither issues nor GraphQL; a project access
token is a bot user, a member of that project only, with a role and
scopes; the Planner role (GitLab 17.7) edits issues, labels and
milestones but, tried live, may not give a task its parent; only a
note's author, or a Maintainer, edits a note.

## Decision

- **Of the project** on GitLab is a member, direct or inherited, active,
  with the **Planner** role or above (access level 15: Planner, Reporter,
  Developer, Maintainer, Owner): who may set a label, so may accept a
  draft with `workline:accepted` — GitHub's owner, member or collaborator
  being who may triage there. A Guest, a Minimal Access member, or anyone
  not a member is outside. The members are read once a run
  (`members/all`); a token that may not read them fails the run, loud,
  rather than taking every reporter for an outsider (principle 12).
- **Bots**: a project or group access token's user
  (`project_<id>_bot_…`, `group_<id>_bot_…`) counts by its role, as any
  member, for the issues it opens; its comment never agrees to a proposal
  (ADR-0021). The engine's own comments are told by their marker, never
  by their author: with a person's token, the line writes as that person.
- **The token**: `WORKLINE_GITLAB_TOKEN`, a **project access token** —
  its own bot user, non-billable, a member of this project only, revoked
  in one click — scope `api` (issues, notes, labels, milestones, the
  members, GraphQL's tasks; `read_api` writes nothing), role **Reporter**
  for a project where workline only keeps the backlog, **Developer** with
  `write_repository` where the same token pushes gardening's branches and
  opens their merge requests (the CI template's one token). Not Planner:
  it may not give a split's child its parent. Never the job token: it
  reaches no issue. Where project access tokens are not offered, a
  personal access token, `api`, of an account made for the line and
  added to the project at that role; the person's own as a last resort.
- **Set up in one command** (docs/ci.md): `glab token create … | glab
  variable set WORKLINE_GITLAB_TOKEN --masked`, the token never shown.
- **A note only its author edits**: the engine edits the last note
  carrying a marker; GitLab refusing (403) — a note another token wrote,
  before the bot took over —, it writes the note anew after it, and the
  last one is read. The old one stays, stale, as a person's would.
- **Closing**: GitLab keeps no close reason. A duplicate is closed with
  GitLab's own `/duplicate #n`, which links the original; anything else
  closes as closed, its reason in the engine's comment. "Not planned" is
  a person's on both forges (ADR-0018).

## Consequences

- On GitLab, a member's issue is refined in place, split, renamed and
  moved to ready as on GitHub; a Guest's or a stranger's is proposed to
  its reporter (ADR-0021).
- A project moving from a person's token to the bot keeps its states:
  each is written anew once, beside the old.
- A role lower than the one advised shows as a refusal: Planner's split
  lists its children in the parent's body (ADR-0022's fallback), and says
  so in the report.
- Left: the Planner role's refusal reported as such, not only as the
  fallback; a group access token, and service accounts, untried; a
  self-managed instance untried.

## Amendment (2026-10-20): comments read without the members list

On a self-managed GitLab, the proposing job, with only `CI_JOB_TOKEN`, read
a merge request's notes but not `members/all` (401). Reading the
reviewer's comment went through the members, so it failed: each push
reviewed the whole merge request again (`record-unread`,
[#552](https://github.com/JN0V/workline/issues/552)).

- **A comment's text needs no member.** What reads a comment by its
  marker alone, as the reviewer's record, reads the notes and never asks
  for the members.
- **A token that may not list the members** (401, 403) is said once a
  run, never asked again. Who wrote each comment is kept, a bot told by
  its name, as above; none counts as a person of the project.
- **Trust still needs the members.** What acts on a person's word — an
  issue's author, an answer, a label's or a reaction's author — fails
  loud, as decided above. The documentalist's records are read from a
  bot's comment alone, said (`members-unread`): one a person's token
  wrote is not taken on its word. Amended 2026-10-21
  ([ADR-0013, amended](0013-what-was-judged-is-not-asked-again.md#amendment-2026-10-21-only-worklines-own-accounts-comment-holds-a-record)):
  a record is read from workline's own account's comment alone, which
  needs no member; `members-unread` is gone.

- **A bot GitLab does not name so** — a service account, an account made
  for the line holding `WORKLINE_GITLAB_TOKEN` — is named by the project:
  `gitlab: {bots: [<username>]}` in `.workline/config.yaml`. Its notes,
  labels and reactions are a bot's, the members read or not. The merge
  policy still asks GitLab who the token's user is (ADR-0042): a name
  written in a file never lets a merge go with no person's yes.
- **The bot's own token**: where the token in use is
  `WORKLINE_GITLAB_TOKEN`, its user (`GET /user`, once) is a bot too, for
  a note whose author the members cannot tell. Not otherwise: that token
  may be a person's, the last resort above, whose word must still count.

Not chosen: giving the proposing job a token of its own, which a project
then has to make and rotate; taking an unknown author for a person of
the project; reusing the committer's `forge-identities`, which lists
commit addresses, not usernames.

Conformance: reviewer/record-read-without-the-members-on-gitlab and the
three documentalist/judged-kept-…-without-the-members-on-gitlab cases.
