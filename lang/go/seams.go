package lang

import host "github.com/boru-lang/boru/host/go"

// newEngine is a test seam (design/TEST-SEAMS.10.md): tests swap it (with
// a t.Cleanup restore) to drive New's construction error arm, which is
// otherwise unreachable because an engine fails to build only when a set
// fails, and none of the language's does once the process has started.
var newEngine = host.New
