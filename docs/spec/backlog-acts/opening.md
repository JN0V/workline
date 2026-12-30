---
type: reference
sources: [internal/line/issue/record/opening.go#Opening, internal/line/issue/record/opening.go#Opening.said, internal/line/issue/record/opening.go#Openings, internal/line/issue/record/opening.go#Openings.holder, internal/line/issue/record/opening.go#Openings.Open, internal/line/issue/record/opening.go#Openings.finish, internal/line/issue/record/opening.go#CodeKey, internal/line/issue/record/opening.go#TitleKey, internal/line/issue/record/opening.go#LabelTriage, internal/line/issue/record/decide.go#ImportKey, roles/product-owner/code/acts/change.go#importedFrom, internal/runner/issues.go#applier.openings, internal/runner/issues.go#applier.openIssue, roles/product-owner/code/backlog.go#acting.split, roles/product-owner/code/backlog.go#acting.openings, internal/forge/forge.go#Forge, internal/forge/gitlab.go#gitlab.issues, internal/forge/local.go#Local.AllIssues]
status: draft
checked: 10dd995f0
verified: agent:documentalist
---
# Opening issues

Part of [Acts on the backlog](../backlog-acts.md): the one way every role opens an issue.

Every role opens an issue through one way (ADR-0018, `record.Openings`),
with no AI:

| Step | What the engine does |
|---|---|
| Key | A finding on code quotes its line (`at: {path, text}`); found again in the file, the key is the file and that line, spaces aside (`issue=<path>#<8 hex>`). Otherwise, or the line not found (`issue-quote-not-found`, said), its title (`issue=title#<8 hex>`). A text a backlog file is imported from keys its own (`import=<path>:<hex>`). Hidden in the body. |
| Looked for | In every issue, open and closed, read once a run (`AllIssues`): the product owner's acts (an import, a split) through their own `Openings`, a role's findings through the run's. |
| Open, holding it | Left as it is: nothing written, whichever role opened it. |
| Closed as not planned or duplicate; for an import's text or a split's child, closed at all | A person's no, or a text settled: nothing written (`issue-closed`, said in the run). |
| A finding's, closed otherwise | Done, or no reason kept (GitLab, the local forge): one comment, once, "found again" with the commit; left closed (`issue-closed`). |
| A finding's title, spaces around it aside, is an open issue's on another subject, a person's or a role's | Left as it is: nothing written, not opened, that issue named (`issue-same-title`, said in the run). |
| New, past `issues-max` | Not opened, a guard against a flood of issues: each one named by its title (`issues-capped`); found again, opened at a later run. Three by default; the product owner's import has [its own cap](import.md) (`open`). |
| New | Opened: the role named in a line — an import's hidden, `<!-- workline:opened from `ROADMAP.md`, lines 7 to 8 by the product-owner role -->`; a finding's, where the role found it when it says (`found`): "Found by the reviewer role while reviewing ccffcb2, outside that change."; for a finding, `<!-- workline:opened-by=<role> -->` and `needs-triage`; the product owner's state, written last, keeping a digest of the text it was opened with (`wrote: {Description: …}`) — a run stopped before it, resumed, finds the issue open and writes what it lacks. |
