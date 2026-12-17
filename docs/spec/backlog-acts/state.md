---
type: reference
sources: [internal/line/issue/record/backlog.go#State, roles/product-owner/code/acts/order_acts.go#HiddenLevel, internal/line/issue/record/backlog.go#ReadState, internal/line/issue/record/backlog.go#readBlock, internal/line/issue/record/backlog.go#hidden, internal/line/issue/record/backlog.go#hide, internal/line/issue/record/backlog.go#FenceFor, internal/line/issue/record/backlog.go#YAMLBlock, internal/line/issue/record/backlog.go#openYAML, internal/line/issue/record/backlog.go#Pending, internal/line/issue/record/acts.go#Did, internal/line/issue/record/acts.go#Done, internal/line/issue/record/acts.go#Undo, internal/line/issue/record/autonomy.go#Read, roles/product-owner/code/acts/autonomy_acts.go#ReadFile, internal/line/issue/record/plain.go#DescriptionName, internal/line/issue/record/plain.go#RolesTop, internal/line/issue/record/opening.go#Openings.finish, tests/conformance/cases/product-owner/no-state-no-act.yaml, tests/conformance/cases/product-owner/broken-state-writes-nothing.yaml]
status: draft
checked: 15cc5ce09
verified: agent:documentalist
---
# The issue's state

Part of [Acts on the backlog](../backlog-acts.md): what the engine keeps of an issue, in one comment on it.

What the engine knows of an issue lives in one comment it keeps on that
issue, marked `<!-- workline:sticky=product-owner/state -->`:

```yaml
sources: [src/export/csv.go#WriteRows]   # what the issue is about, in the code
confirmed: 1a8e5a4                       # the commit it was last found true at
judged: 1a8e5a4                          # the commit the role last read it at
comments: 2                              # an older engine's count of the comments it read; `heard` now (A person's answers)
body: 3f9a1c0e2b7d                       # a digest of its body, when last read or written
priority: 2                              # the priority the role last set; -1, set in a field whose values are hidden (Ordering)
effort: 1                                # the effort the role set, once; -1, set in a field whose values are hidden (Ordering)
title: The CSV export drops the last row  # the title the role last set (Renaming)
kind: bug                                # the kind label the role set, once: another, or none, is a person's (the kind)
split: [13, 14]                          # the children it was split into (Splitting)
after: {14: [13]}                        # the blockers its split set among the children (What an issue waits on)
kept: ['src/export/csv.go:b2a6ba892dee'] # announcements as obsolete kept open, by their quote (Closing)
sections:                                # its Need and Scope as last read or written (A changed need)
  Need: Every row exported, so a report counts what was sold.
  Scope: WriteRows in src/export/csv.go.
wrote: {Scope: cb1c26c09a46}      # the sections the role wrote, a digest of each text (A spec read before ready); Description, the text a role opened it with
answered: 3f9a1c0e2b7d                   # the review of its spec last given to the agent, by the body it read
revised: [Scope]                  # the sections it was given to rewrite with that review (A spec read before ready)
plain: 9b0e7d1c2a44                      # its description as an earlier engine rewrote it in plain words: still the role's (Refining to ready)
deleted: [Validation]                    # sections the role wrote and a person deleted: never written again
proposed:                                # the acts proposed on it, each as decided, since a day (On the issue)
  - {act: rename, line: 'Rename #9 to …', since: '2026-10-08', proposal: {do: rename, issue: 9, title: …}}
done: [{act: ready, level: normal}]      # its acts done alone a person may undo (Trust)
undone: [{act: rename, evidence: …, day: '2026-10-08'}]  # its acts a person undid: that kind proposed here
did: [{act: refine, level: normal, day: '2026-10-08', at: 1a8e5a4, model: 'claude:claude-sonnet-5', body: 3f9a1c0e2b7d, line: …}]  # what the role did, its day, what it read; `yes` when a person's
closed: close-duplicate                  # the kind it was closed with: open again, undone (Trust)
label: workline:proposed                 # the label the role put on it while it waits on a person
aside: 3f9a1c0e2b7d                      # set aside by a person, at this body: nothing proposed until it changes
heard: 2                                 # the comments that count the role read: one more is a person's word since
heard-last: '2894531207'                 # the id of the last of them: one deleted and another written is still unread
revisions: 1                             # its drafts revised for a person's comments
rules: 2                                 # an older engine's way of reading: still read, no longer set nor acted on
left: bob                                # left to a person past its revisions, after bob wrote: said above while it waits
proof: {kind: docs-checks, reason: "…", answers: af1c2ed6ea0a}   # the proof kind it picked where the tester found no test possible, the tester's word it answers (No test possible)
no-test: af1c2ed6ea0a                    # the tester's "no test possible" last given to the agent
retest: af1c2ed6ea0a                     # the tester's "no test possible" it sent the issue back to its tests for, unchanged: tried again once
silent: "its body holds no text under a heading named Scope, …; `sources` dropped: …; its note: …"  # read and left with nothing that refines it, the acts dropped, and why: said above until the role acts on it
unread: 3f9a1c0e2b7d                     # the body whose Validation it was told once to rewrite in a form the tester reads
assumed: 2                               # the round of the question it took an assumption on (A question nobody answers)
assumed-at: '2026-10-09T08:00:00Z'       # when: a person's comment after it answers it
told: 2                                  # the round the agent was told is unanswered past acts.ask.wait
drafts-told: '3f9a1c0e2b7d@2026-10-09T08:00:00Z'  # the wait its drafts got no answer for, by body and since when, the agent was told to weigh: once, until either changes
size: large                              # the size tier the role granted, once: taken off, a person's (Split on size)
split-after-tests: true                  # a bug predicted past its size at refine: split once its tests are written (Split on size)
answer-held: 1                           # the counted comments it held when its ready, or a question they answered asked again, was held: read once more
answer-asked: 'Which rows are lost?'     # that question, when the hold was for it: the next task names it and says not to ask it again
dropped: 3f9a1c0e2b7d                    # the body whose Scope rewrite was dropped whole: the line wakes the role on it again, once
asked-on: 3f9a1c0e2b7d                   # the body the role last asked its reporter on, moved onto each body the line writes since (Questions that time out)
asked-lines: [1c2d3e4f, 9a8b7c6d]        # that body's lines and those the line wrote since: a `ready` quoting words outside them quotes a person's answer
```

The comment says, above the state, what the role did and proposes there,
the state below it in an HTML comment, out of sight on the page and in the
mail ([On the issue](on-the-issue.md)). The block's fence is longer than any
run of backticks in it: a text holding a code fence is kept as written.
What would end the HTML comment (`-->`, `--!>`) is escaped (`--&gt;`, `--!&gt;`),
`&` as `&amp;`, and read back as written; a state an earlier engine
folded in `<details>` still reads.

Each act in `did` keeps what its run read, for the weekly sample to
re-check it on that (ADR-0046): `at`, the commit the run's `pre` ran on;
`body`, the digest of the issue's body `pre` read (`in/read.yaml`, every
open issue's); `model`, the agents and models the run asked
(`<agent>:<model>`, a comma between two), none for an act a person
accepted. An engine before ADR-0046 kept none of them.

`sections`, `wrote` and `deleted` keep each section under the heading it
had in the body, and are read by its meaning
([ADR-0039](../../adr/0039-issue-sections-are-read-by-meaning-the-kind-is-the-forges.md#old-names-read-forever)):
a section deleted under one heading is never written under another of
the same meaning.

Two carrying the marker, the last is read: on GitLab only a note's author
edits it, so one another token wrote is left, and the state is written
anew after it
([ADR-0023](../../adr/0023-the-project-bot-keeps-a-gitlab-backlog.md#decision)).

An issue without that comment, or with one that does not read, is never
acted on: an act on it is dropped (`no-state`, `state-broken`) and nothing is
written on the issue. One that does not read is never taken for none, which
would write a state anew over what the role held there: `pre` says it each
run, a warning (`state-broken`, #302), until a person mends that comment or
deletes it ([A record it cannot read](../../troubleshooting-product-owner.md#a-record-or-a-file-it-cannot-read)).
The role's `pre` gives an issue with none its first state, `confirmed`
at the commit the run is on, with no sources until an act names them; one not read in that run is read at a later one. An issue another role opens for what it found outside its task
(the reviewer's, ADR-0020) gets its state from the engine as it is opened —
its sources, and the commit it was seen at — and `needs-triage`; it is
never read yet, so a later run reads it, in its catch-up after a person's
issues ([Reading](reading.md)), and its agent is told it is that role's
draft to refine ([ADR-0018](../../adr/0018-the-product-owner.md#opening-issues-for-every-role),
[Opening issues](opening.md)). The `proof` record is told in
[No test possible](refine-tests.md#no-test-possible-a-proof-kind-picked).
