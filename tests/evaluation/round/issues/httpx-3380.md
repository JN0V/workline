---
title: The `extensions` arguments are typed as mutable mappings
kind: bug
source: https://github.com/encode/httpx/pull/3380 (its description, merged 2024-11-28; no issue was opened)
---
The `extensions` arguments should be annotated as `Mapping[str, Any]`, not mutable mappings.
The `.extensions` property is a dict, though that is httpx's responsibility to deal with.

Switching the typing in this direction is a non-breaking change.
