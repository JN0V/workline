---
title: Zstandard data is incomplete on HEAD requests
kind: bug
source: https://github.com/encode/httpx/issues/3411 (opened 2024-11-22; fixed by https://github.com/encode/httpx/pull/3412)
---
Tried to do a HEAD request with a server answering with `zstd` encoding by default but since the content is empty `ZStandardDecoder` is raising `DecodingError("Zstandard data is incomplete")` when calling `flush()`.

Tried to fix the problem by adding a check if `ret` is empty:

```python
    def flush(self) -> bytes:
        ret = self.decompressor.flush()  # note: this is a no-op
        # If content is empty, no need to wait for EOF
        if not self.decompressor.eof and len(ret) > 0:
            raise DecodingError("Zstandard data is incomplete")  # pragma: no cover
        return bytes(ret)
```

It is working for me but I don't know if there is other implications with this modification.
