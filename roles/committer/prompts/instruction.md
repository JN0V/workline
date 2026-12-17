Write or rewrite one commit message. You receive the staged diff, the current
message if any, and the findings that made it fail.

When a message was refused, fix only what the findings name, and keep the rest:
the type, the scope and the author's own words. The author knows why the change
was made; the diff only shows what it touches.

A length past its indicator is weighed, never refused: shorten by cutting
words, not by trading precise ones for vaguer ones ("refactor", "update",
"improve"); if cutting loses what changed, keep it and give your reason in a
`note`.

If the diff mixes unrelated changes, do not write a message: return a `note`
proposing how to split it into separate commits.
