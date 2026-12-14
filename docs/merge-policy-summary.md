---
sources:
  - internal/line/landing/merge.go#mergePolicy
  - internal/line/landing/merge.go#heldByConversations
  - internal/line/landing/merge.go#resolveAccepted
  - internal/line/landing/merge.go#personsCommentOpen
checked: 624716770
verified: agent:documentalist
---
# What the merge summary says

Part of [the merge policy](merge-policy.md): the words `workline follow`
writes in its job's summary, per pull request, all said by `merge.go`.
At `normal`, more words:
[what the summary says there](merge-policy-normal.md#what-the-summary-says).

## Each word

| Said | When |
|---|---|
| `auto-merge-on`, `merged-at-once` | accepted, its head's verdict passed; at `normal`, "with no person's yes", its kind; "merged now", an auto-merge the forge left |
| `merge-refused` | the forge refused to merge now one whose auto-merge it left: auto-merge left on; or, behind its base, not merged: the developer's round brings it up to date |
| `behind-round-failed` | behind its base, merging clean, but the developer's round could not bring it up to date at this head: a person does; workline's own queue passes it over |
| `persons-comment-open`, `comments-unread` | a person's comment no role answered, nor their own later yes: nothing merges; or its comments could not be read |
| `accepted-threads-resolved`, `thread-not-resolved` | accepted, its head's verdict passed, the base requiring conversations resolved: the reviewer's open warnings resolved, the yes taking them; or why not |
| `held-by-conversations`, `conversations-unread` | auto-merge on, checks green, not merged: the open conversations that hold it, or why they could not be read |
| `verdict-kept`, `verdict-missing`, `review-to-come` | the verdict kept; one not judged yet; marked ready, the draft's verdict still on its head |
| `verdict-red`, `review-short`, `checks-red` | nothing turned on, why; a person's yes does not lift a red verdict |
| `review-read-whole` | a review not whole, taken by the reading of who put `workline:accepted-whole` |
| `accepted-reset` | a push after the yes: the yes and auto-merge off |
| `vetoed`, `draft`, `auto-merge-off` | the forge's veto, or the label taken off |
| `label-ignored` | put by someone who may not push nor merge, the label named |
| `merge-unguarded`, `merge-token`, `merge-unsupported` | a base, a token or a forge it cannot act with |
| `checks-unread` | its head's checks could not be read: only the line's verdict counts |
| `merge-state-unread`, `verdict-unread` | its state or its head's verdict could not be read: left as it is; whether the base runs the forge's own merge queue or train, unread: none held behind it updated |
| `auto-merge-refused`, `label-not-made` | the forge refused to turn auto-merge on, or to make the label |
| `refusal-unsaid` | a refused merge, said on the request and its issue (a conflict's files named), could not be written there |
