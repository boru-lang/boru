// Package process holds the words of boru's process model: BEAM-style
// processes, in-process services, and the Patrun dispatch table they route
// through. Each is a set of its own:
//
//   - InstallProcess: spawn, self, send, receive, register, whereis and
//     unregister (design/PROCESSES.0.md). A process runs a body on a fork
//     of the registry, on a goroutine of its own, and takes its messages
//     from a bounded mailbox; the runtime under the words is the kernel's
//     (core.ProcessRuntime).
//   - InstallService: service, add, call, send, state-of and wrap
//     (design/SERVICES.0.md). A Service holds private state and answers
//     requests through a Patrun of handlers, one request at a time.
//   - InstallPatrun: patrun, find and patterns, and add and remove over a
//     Patrun. A Patrun maps patterns to values, and finds the most specific
//     pattern a subject matches.
//
// The sets are praxis's, not pure's (design/CLI-BASE-LAYER.0.md §3.3,
// §3.6). spawn starts a goroutine; send, receive and the names processes
// register share state across goroutines; a Service holds a lock while a
// handler runs, and a Service that boru:net connects forwards its requests
// over the network. Under a host's policy (praxis.HostPolicy), spawn asks
// the policy's `process` scope first, and is refused where the scope is
// not installed. Patrun computes from its arguments alone, but its type,
// like Pid's and Service's, is one of basic's content types
// (github.com/boru-lang/boru/basic/go/content), which link the network
// packages, so a pure module cannot take it; and the receive clauses and
// the services route through its trie. A host can still install the table
// alone.
//
// Each set is installed once per registry (core's Install). The words'
// documentation is pure's (github.com/boru-lang/boru/pure/go/help).
//
// # Use
//
// A host installs the sets after basic's fundamental words (def, fn and
// the rest a program is written with) and pure's computation words:
//
//	r, err := core.NewRegistry()
//	if err != nil {
//		return err
//	}
//	for _, install := range []func(*core.Registry) error{
//		basic.Register, pure.Register,
//		process.InstallPatrun, process.InstallProcess, process.InstallService,
//	} {
//		if err := install(r); err != nil {
//			return err
//		}
//	}
//	r.InitRootContext()
//	r.MarkReady()
package process
