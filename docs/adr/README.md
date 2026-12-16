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
  record replaces it; `removed`, with the date and why, once what it
  decided is undone and nothing replaces it.
- **A new decision is a new record**, numbered next, its file named by
  the decision in words. One that replaces an older one says so; the
  older one's Status line names it.
- **An amendment changes the decision**, and only that: its Decision and
  Consequences say what now holds, the Status line its date and pull
  request. It adds no journal, measure, plan nor try: those stay in the
  issue or the pull request, which it links.
- **A record that seems long, or reads like a journal**, is an indicator,
  not a ban: ask what in it decides, and whether the rest belongs to an
  issue or a pull request. The answer may be to leave it, saying why.
  Many records older than this page hold journals and measures; they stay
  as they are until a change touches them.
