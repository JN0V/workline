package main

// The compiled-in roles: each joins the registry in its init()
// (internal/runner/contract), and `workline builtin` finds its steps there. The
// list is shared with the tests (docs/spec/layout.md).
import _ "github.com/JN0V/workline/roles"
