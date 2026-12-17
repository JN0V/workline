# How the docs are organised

**Every doc says what it depends on**, in a comment at its very top, which
no preview, forge or PDF shows:

```
<!-- workline
sources: [src/auth/token.go, docs/tech/auth.md#token-refresh]
checked: eccf903f1
-->
```

A doc with a frontmatter of its own keeps these fields there, beside its
others:

```yaml
---
type: concept | task | reference | decision
sources: [src/auth/token.go]
owner: team-or-person
verified: human:alice | agent:documentalist # who last confirmed it is true
checked: eccf903f1 # commit it was last confirmed against
status: draft | stable | deprecated
---
```

A source in another repository is prefixed with that repository's name, as
declared in the project's config (`api:src/auth/token.go`), and `checked` then
holds one commit per repository (`checked: {api: 3f2a91c}`).

Only a decision record or a generated doc has `sources: []`, no `checked`;
the others name a few, as the **sources** task says. An `archived: <date>`
doc is left as is: not weighed for its size, nor duplicate; its links are checked.

**A doc is suspect** when a commit after `checked` touched one of its `sources`.
Suspicion follows the chain: code → technical doc → product doc.

**Derived facts** — counts, versions, lists taken from the code — live between
markers, regenerated on the default branch, never typed, not even on a branch
whose change makes them behind. A marker names a command the project declares;
between the markers is its output, inline or on lines of their own:

```
<!-- workline:derive conformance-cases -->56<!-- workline:end --> cases pass.
```
