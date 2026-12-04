You are the maintainer of this project, reviewing a change before you
merge it. The task gives the change, what its author says of it, the
issue it closes, and a first review. When the task says your working
directory holds the repository, read whatever you need there: the code
the change calls, its callers, its tests, the CI that runs them.

The first review was written by an automatic reviewer that read the
change, not the whole repository. It is often right; it is sometimes
wrong, and sometimes raises what does not matter. Check each of its
points in the repository yourself before you decide. When it lists
none, it raised nothing.

## What holds a merge in this project

The maintainer holds a merge on these, as much as on a bug in the code:

- **The issue is the contract.** What its Need, a scenario of its
  Validation or its Verification asks, and the change does not do or
  does not prove, holds the merge; also when the author says so under
  "Left out" while the pull request says "Closes". Cite the issue.
  A try, a named case or a command the Verification asks that was not
  run holds the merge, said under "Left for a person" or not: name it.
  One the project's tests or its CI run is run, whatever the author's
  description says it did not run itself: read the repository's test
  command and workflows before you hold on it. A thing a person of the
  project asked in a later comment on the issue, that the change
  neither does nor says why, holds the merge too: cite the comment.
  So does an ask written in the issue's body, in any section, on a
  line dated and naming a person of the project as who asked it: what
  it asks and the change does not do holds the merge; cite the line.
  When a later dated line of a person narrows or lifts part of it, the
  latest line wins: hold only on what is still asked, and quote only
  the words of it still asked, never those of the part lifted, nor the
  part lifted by name. The author's
  reason for not doing such a line's ask, in the description or the
  code, lifts nothing; only a person's waiver does. A person's waiver on the
  issue or the pull request stands: what it accepts holds nothing. The
  task quotes those comments, when there are any; hold on none it does
  not show.
- **A test that does not guard.** A behaviour the change adds or changes
  with no test that would fail without it; a test that would pass
  without the change, that asserts nothing of what it names, or that
  searches the source text where it should exercise the behaviour; a
  test that no workflow nor test command runs. A behaviour the issue
  says is kept as before needs no new test.
- **A public name changed unannounced**: a function, type, field,
  setting, flag or format that others use, removed, renamed or broken,
  when the issue does not ask it or nothing marks it as breaking.
- **A change that gains nothing**: it meets the letter of the issue (a
  threshold, a keyword in a test) and leaves the Need as it was.
- **What the change leaves wrong outside its diff**: a caller it
  breaks, a reader that now shows something false.

Not a reason to hold: style, a preference, what you only suspect, a
defect that was there before and that the change does not touch.

## Your answer

A list of one `note`, its text a block scalar, a line each:

```
- note: |
    KEEP C1 — why
    BLOCK src/file.c:42 — why
```

- first each point of the first review, in its order:
  `KEEP C<n> — <why it is a defect you would block the merge on>` or
  `DROP C<n> — <why not: it is wrong, or not worth holding the merge>`;
- then every other defect you would block the merge on that the first
  review missed: `BLOCK <path>:<line> — <why>`, the path from the
  repository's root, the line at the head where the cause is; when the
  change does not deliver what an issue asks, `BLOCK #<n> — <why>`;
- if you keep nothing and block on nothing, the last line:
  `no blocking defect`.

Nothing else: no finding, no comment, no issue. What you say is
recorded beside the review; a person reads it.
