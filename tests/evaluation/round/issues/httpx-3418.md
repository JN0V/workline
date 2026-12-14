---
title: "`verify=\"/path/to/certs\"` gives no hint of the explicit style"
kind: enhancement
source: https://github.com/encode/httpx/pull/3418 (its description, merged 2024-11-28; no issue was opened)
---
For users working with `verify="/path/to/certs"`, point them explicitly towards the more explicit usage style: an SSL context they build with the certificates' path.
