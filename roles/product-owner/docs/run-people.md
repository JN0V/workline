---
sources: [roles/product-owner/role.yaml, roles/product-owner/prompts/instruction.md, roles/product-owner/prompts/policy.md, roles/product-owner/code, roles/product-owner/code/acts]
checked: 8cf46c17
verified: agent:claude-code
---
# Product owner — a run: people

Part of [a run](run.md), steps 4 and 5, then imports: a person's comment,
the reporter, a file imported, the issues other roles open.

## 4. A person's comment

On an issue with nothing waiting on you — set aside, or read and left —,
a comment of yours or of its reporter is read first, the agent told your
word decides.

- **Set aside, then commented on**: it is brought back, your comment
  quoted to the agent; it completes, proposes or moves it to `ready` as
  for any issue, unless you say otherwise ("not now", "leave it").
- **Said with the "not now"**: a comment written before you took
  `workline:proposed` off brings nothing back.
- **Asking a split**: your latest comment saying to split the issue has
  the split proposed for your yes, though `split` is off by default;
  never where the project set `split` off itself.
- **Overturning your Scope**: what your comment changes is written into
  the Scope, which says once which of your rules the new one replaces.

On an issue waiting on you, it is "revise":

- the issue is read first, the agent told to revise;
- it rewrites its own sections in place — a draft, or a text as it wrote
  it — never yours;
- 👀 on each comment read, then one line in reply;
- your answer to its question settling its drafts: rewritten, then
  moved to ready, your words quoted
  ([assumptions](writing.md#assumptions)); a point it leaves open is
  asked alone, the question saying what is open;
- one revision a run, `acts.ask.rounds` less one at most (one at
  `cautious`, the default level; two at the others); past them, one
  line "left to a person" in the summary, and said in its own comment
  on the issue, edited in place, never a new one.

## 5. The reporter

- **Never asked what is settled**: what the issue, any of its
  sections, its comments or the code answer, whoever raised the
  question — another role too; the agent says on the issue where it
  is settled instead, keeps your scenario that checks it, and adds no
  copy of it. The role's own judgement, its prompt says so. An ask beside
  the code the same run names (`sources`) is asked; that code is read
  at the next run all the same.
- **Asked what is open**: a choice nothing settles — the role's own
  reading settles none — is asked, never picked by the role in the
  Scope nor in your sections until you answer; a technical one left
  unanswered past its delay is assumed
  ([assumptions](writing.md#assumptions)), a product choice never. A
  scenario it would add to your Validation is proposed for your yes,
  the other way named: the case held elsewhere, or left out.
- **Asked about a cost**: a change that breaks what users have today
  for no gain they see is proposed not planned, or you are asked
  whether the gain is worth it; no build is drafted before you answer.
- **Asked again** only after they answered, `acts.ask.rounds` times at
  most: the agent asks only what the conversation still lacks; whether a
  question repeats one asked before is its judgement, the engine posts
  what it asks, and the rounds bound a repeat.
- **An outsider's issue** gets no section in its body: the engine comments
  to its reporter what it understood and the sections it would write. A
  reply `agreed`, or `workline:accepted`, has them written; with the
  label, an answer since from the reporter or the project is read by the
  agent first, and its `refine` is written instead. If that
  comment's hidden block does not read, nothing is written, said each run
  (`proposal-unread`): copy the sections in by hand.

## Importing a file

On `import`, `workline issues import <file>` has the agent read a committed
file a share at a time
([the command](../../../docs/commands-work.md#workline-issues-import)):

- each item still to do opened as an issue quoting it, never twice;
- every other line answered with why (`skip`);
- every item mapped to its issue or reason; a line with neither listed for
  a person (exit 2).

## Opening issues

Every role opens an issue through one way the engine keeps for the
product owner
([backlog acts, "Opening issues"](../../../docs/spec/backlog-acts/opening.md)):
a key per subject, never opened twice; the role named, `needs-triage`; a
cap a run (`issues-max`).
