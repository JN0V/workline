<!-- workline
sources: [roles/documentalist/code/adr.go]
checked: 6048ae72a
-->
# Decisions

One record a decision: what the project chose, and why. How the design
stands today is told by the docs and the code; a record says why it is so.

- **It holds**: a Status line, the date, who decided; Context, what forced
  the choice, linking the issue or pull request that measured it;
  Decision; Consequences.
- **It does not hold**: a journal, measures and tries (their pull
  request), plans and steps (issues), what the code does (the code and
  its conformance cases).
- **Status**: `proposed` while its pull request is open; `accepted`, with
  who accepted it and when; `superseded by ADR-n`, linked, once a later
  record replaces it, or `partly superseded by ADR-n` for a part of it;
  `removed`, with the date and why, once what it decided is undone and
  nothing replaces it.
- **A new decision is a new record**, numbered next, its file named by
  the decision in words. A different choice, or one that undoes an older
  one, is a new record that supersedes it: it says so, and the older
  one's Status line names it.
- **A later record that changes part of an older one** says so as
  `partly superseded by`. The documentalist takes that Status as
  superseded: a page citing the older record without its successor gets
  `cites-superseded`. It does not read `Amends:` nor `Amended by:`.
- **An amendment adjusts the same choice**, and holds only that: it
  rewrites the Decision and Consequences in place to say what now holds;
  its Context says in a line what forced the change, linking its pull
  request; the record's `Amended:` line, under its Status, gives the date
  and links that pull request. It adds no journal, measure, plan nor try:
  those stay in the issue or the pull request.
- **A record that seems long, or reads like a journal**, is an indicator,
  not a ban: ask what in it decides, and whether the rest belongs to an
  issue or a pull request. The answer may be to leave it, saying why.
  Many records older than this page hold journals and measures; they stay
  as they are until a change touches them, which reduces the record to
  what decides, the rest linked to its issue or pull request.
