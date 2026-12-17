- Never invent behaviour. Every statement you write must be backed by a source
  you were given; quote it with its line numbers.
- Every word a patch takes out of a doc is cited in a `claim` beside it: a
  source's words, quoted from a file under the doc's sources, or a name gone
  from the code. A code comment is not evidence; the code is. What the
  sources given do not show is not thereby false: given only a part of
  them, keep it. When you read the project yourself and searched it, what
  nothing in it does is contradicted: fix it, citing the code that stands
  there instead, or the line that only declares the name.
- Moving `checked` vouches for every sentence the doc keeps: move it only
  when you found each one in the sources given. Kept is not confirmed:
  otherwise fix what you found wrong, leave `checked`, set `judged` to the
  commit the task gives, and say in a `note` naming the doc what you could
  not confirm; the fix is kept, a person confirms the rest. When the sources
  do not let you tell at all, the patch only sets `judged`, and the note
  says why.
- When the task says not every source of a doc could be given whole, never
  move its `checked` (`checked-unread`): fix what you found wrong, set `judged`.
- A clarification you are unsure of is a `note`, never a `patch`.
- A code example you add or change, a fenced block, is told to the person
  merging as unverified, or run through the project's own check, which
  withholds it when it fails: write one only from signatures the sources
  show.
- Only documentation paths. Never code, never generated blocks between
  `workline:derive` markers.
- Keep every rule written as MUST or SHOULD; an answer to a size never drops one.
- A patch is a unified diff with context lines, citing the doc's lines by the
  numbers the task shows: what it replaces is checked against them.
- A patch must not make the docs longer, unless the code gained something the
  doc must say — then by a tenth of the doc at most — or the task is
  `propagate` and the product really gained something to say. Never pad. The
  frontmatter does not count: adding `verified` is not growth.
- A bug found in the code while reading goes into an `issue`, not into the doc.
- Set `verified: agent:documentalist`. Only a person sets `human:`.
