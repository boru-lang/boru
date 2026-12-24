// Package praxis is where boru's effects live: the words that read or
// change anything outside the engine, and what they act through.
//
// The words come here from the language layer (lang/go) a family at a
// time. The first are each in a package of its own that imports the
// kernel, and pure where it needs it, so a host takes the set without the
// rest of praxis: print (praxis/go/output), the source-location words
// __folder and __file (praxis/go/fileinfo), and the boru:rand,
// boru:time-util and boru:log modules (praxis/go/modules/rand,
// praxis/go/modules/timeutil and praxis/go/modules/log). This package
// links the capability implementations, and with them the network code.
// boru:io (praxis/go/modules/io) reaches the file system, the environment
// and the terminal through this package's slots, so it imports it; so do
// the process model's words (praxis/go/process), whose spawn asks the
// policy through it.
//
// What this package holds is how a word reaches the effects its host
// allows: the capability slots of a registry and the accessors over
// them. A host installs a capability — the file system, the policy,
// the clock, the environment, the terminal probe, the HTTP transport, the
// debugger's hooks, the script's arguments — with a SetHost function, and
// a word reads it back with the matching Host or Effective function:
//
//   - [SetHostPolicy] and [HostPolicy]: the permissions a run has
//     (praxis/go/policy). Install it first: [SetHostFileOps] and
//     [SetHostEnvOps] wrap what they install in it, and every SetHost
//     function leaves its slot empty when the policy uninstalls the
//     capability's scope;
//   - [SetHostFileOps], [HostFileOps] and [EffectiveFileOps]: the file
//     system. Under a policy each operation is checked first
//     ([NewPermissionedFileOps]), and the path it is handed is the clean
//     path the rule was matched against. With the capability uninstalled,
//     HostFileOps answers [NotInstalledFileOps], whose every operation
//     fails with a [*NotInstalledError], so a word never meets a nil.
//     EffectiveFileOps follows the program's own `__sys.fs` switches to an
//     in-memory file system or one over the host's, and contains a module
//     body's writes while `boru check` runs it; [FileAccessUnrestricted]
//     reports whether reads go to the disk with nothing between, and
//     [AontuIncludeRefusal] refuses an aontu source that may include a
//     file unless they do, as aontu reads an include itself;
//   - [SetHostEnvOps] and [HostEnvOps], the environment, each name checked
//     against the policy's env scope, a refused name reading as unset; and
//     [SetHostStreamProbe] and [HostStreamProbe], the terminal probe. With
//     neither installed a run sees no environment and no terminal;
//   - [SetHostClock] and [EffectiveClock], [SetHostHTTPOps] and
//     [EffectiveHTTPOps]: the clock and the HTTP transport, the wall clock
//     and the default transport when the host gives none;
//   - [SetHostDebugOps], [EffectiveDebugOps] and [RemoveHostDebugOps], the
//     debugger's stepping hooks; [SetHostScriptArgs] and [HostScriptArgs],
//     the script's own arguments.
//
// [PolicyRefusal] gives a capability gate's refusal the code a program's
// error handler dispatches on: permission_denied when a rule said no,
// capability_not_installed when the policy took the capability away.
// [PolicyResolver] is that gate for `import "boru:…"`: in front of a
// host's native-module resolver it refuses, with the same codes and before
// the module is built, an import the policy's modules scope denies or a
// module its per-module install:false takes away.
//
// The keys of the slots are the Cap constants. [CapSQLite] holds the
// host's table store: boru:io stores a table it reads there, and the
// store and its accessors are praxis/sqlite/go's, so praxis links no
// SQLite. A slot whose value or
// accessors belong to a family still in the language layer — the TLS
// identities and transports — keeps its key there, beside them, and comes
// here with that family, as boru:log's sinks and boru:io's formats went
// to their modules.
package praxis
