package io

import (
	"fmt"
	"sort"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// natives builds the input/output words of the loadable `boru:io` module
// (namespace `IO`). A build registers them ONLY on the module's home
// (build, io.go) — they are deliberately absent from a program's own
// registry. Most handlers are not here: printstr and trace run the
// kernel's (core.PrintstrHandler, core.TraceHandler), and read and write
// are readwrite.go's.
//
// `streamKind` is the per-import StreamKind type (minted by
// mintStreamKind into the module's home). It tags the
// stdin/stdout/stderr handles and types the read/write Stream
// signatures, so a stream target is type-distinct from a file path —
// without StreamKind being a global builtin. The stdin/stdout/stderr
// handlers are closures over it so each module instance stamps its own
// StreamKind onto the handles it returns.
//
// `print` is NOT here: it stays a core word so basic output needs no import.
//
// FILE I/O IS PATHON-ONLY. Every filesystem target is a `Scalar/Micron/Pathon`
// — string paths are NOT accepted (write `IO.read (make Pathon "data.csv")`,
// not `IO.read "data.csv"`). This keeps a file target type-distinct from an
// arbitrary string and from a stream handle, so one polymorphic verb dispatches
// unambiguously on the argument's TYPE. read / write additionally accept a
// StreamKind handle (stdin / stdout / stderr).
//
// `list` and `remove` are NOT here: they are exported as POLYMORPHIC WORD
// EXTENSIONS of the core `list` / `remove` words (built by wordExtensions with
// core.NewWordExtension), so after `import "boru:io"` the BARE words gain a
// Pathon overload — `list somePath` / `remove somePath` — rather than a
// separate IO.list / IO.remove. Their handlers (listHandler / doRemoveWord)
// live in fs.go and are shared with those extensions.
//
// At dispatch the module FnDef wrapper short-circuits to the inner native's
// handler, which runs against the LIVE registry of the calling program, not
// the module's home — so IO.read / IO.write reach the host
// FileOps and IO.stdout / IO.trace / IO.printstr reach the host Output writer
// exactly as the former core words did.
//
//	printstr  write a value's formatted form without a trailing newline
//	read      read a file (Pathon) or stream (StreamKind); optional options map
//	write     write a file (Pathon) or stream (StreamKind); value; optional options map
//	stdin     the standard-input stream handle (a StreamKind atom)
//	stdout    the standard-output stream handle (a StreamKind atom)
//	stderr    the standard-error stream handle (a StreamKind atom)
//	trace     run a list as a sub-program with step-by-step tracing
//	folder    create / list a filesystem folder (Pathon; optional options)
//	stat      describe a Pathon, returning a FileInfo record or `none`
//	move      rename/move a Pathon to a Pathon destination
//	copy      copy a Pathon to a Pathon destination ({recursive} for a tree)
//	link      create a symbolic (or {hard}) link at a Pathon destination
//	touch     create/update a Pathon and apply {mode,mtime,atime,size}
//	watch     run a body per change event on a Pathon (returns a Watcher)
//	unwatch   stop a Watcher, closing its event stream
//	mount     install a map of boru handler fns as the filesystem
//	unmount   restore the filesystem that was active before mount
func natives(t moduleTypes) []core.NativeFunc {
	streamKind, fileType, watcherType, handleType := t.streamKind, t.fileType, t.watcher, t.file
	lockType, mmapType := t.lock, t.mmap
	streamHandle := func(name string) core.NativeFunc {
		return core.NativeFunc{
			Name: name,
			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{newStreamAtom(name, streamKind)}, nil
				}),
				Returns: []*core.Type{streamKind}, BarrierPos: -1,
			}},
		}
	}
	// statImpl closes over fileType so the stat handler can tag records with
	// the module's FileType atoms.
	statImpl := func(hasOpts bool) func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
		return func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
			return statHandler(a, r, fileType, hasOpts)
		}
	}
	// watchImpl closes over watcherType so each import's watch handles
	// carry its own Watcher identity. watchOptsImpl threads the {recursive
	// match} options map (the third arg) through to the same handler.
	watchImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doWatchWord(a, r, watcherType, core.Value{})
	}
	watchOptsImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doWatchWord(a, r, watcherType, a[2])
	}
	unwatchImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doUnwatchWord(a, r)
	}
	// openImpl closes over handleType so each import stamps its own File
	// identity; seek/flush/close/read-handle/write-handle reach the handle
	// payload structurally, so they need no type.
	openImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doOpenWord(a, r, handleType)
	}
	seekImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doSeekWord(a, r)
	}
	flushImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doFlushWord(a, r)
	}
	closeImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doCloseWord(a, r)
	}
	readHandleImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return readHandleWord(a, r)
	}
	writeHandleImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return writeHandleWord(a, r)
	}
	lockImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doLockWord(a, r, lockType)
	}
	unlockImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doUnlockWord(a, r)
	}
	mmapImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doMmapWord(a, r, mmapType)
	}
	readMmapImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return readMmapWord(a, r)
	}
	writeMmapImpl := func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return writeMmapWord(a, r)
	}
	return []core.NativeFunc{
		{
			Name: "printstr",
			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TAny},
				Impl:    core.Go(core.PrintstrHandler),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		{
			Name: "read",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TMap}, Impl: core.Go(readOptsHandler), Returns: []*core.Type{core.TAny}, ReturnsFn: readReturns(true), BarrierPos: -1},
				{Args: []*core.Type{core.TPathon}, Impl: core.Go(readHandler), Returns: []*core.Type{core.TAny}, ReturnsFn: readReturns(false), BarrierPos: -1},
				{Args: []*core.Type{streamKind, core.TMap}, Impl: core.Go(readOptsHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
				{Args: []*core.Type{streamKind}, Impl: core.Go(readHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
				// File-handle reads: {offset}/{length}/{enc} slice the handle.
				{Args: []*core.Type{handleType, core.TMap}, Impl: core.Go(readHandleImpl), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
				{Args: []*core.Type{handleType}, Impl: core.Go(readHandleImpl), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
				// Mmap-region reads: {offset}/{length}/{enc} window the map.
				{Args: []*core.Type{mmapType, core.TMap}, Impl: core.Go(readMmapImpl), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
				{Args: []*core.Type{mmapType}, Impl: core.Go(readMmapImpl), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
				{Args: []*core.Type{core.TMap, core.TPathon}, Impl: core.Go(readOptsRevHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
				{Args: []*core.Type{core.TMap, streamKind}, Impl: core.Go(readOptsRevHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			},
		},
		{
			// write returns the target it wrote to (the Pathon, or the Stream
			// handle for a standard stream), so the result can be threaded
			// straight into read.
			Name: "write",
			Signatures: []core.Signature{
				// Binary writes: a Bytes payload is written verbatim (more
				// specific than the TAny/TString sigs, so it wins dispatch).
				{Args: []*core.Type{core.TPathon, pure.TBytes, core.TMap}, Impl: core.Go(writeBytesOptsHandler), Returns: []*core.Type{core.TPathon}, ReturnsFn: writeReturns(), BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, pure.TBytes}, Impl: core.Go(writeBytesHandler), Returns: []*core.Type{core.TPathon}, ReturnsFn: writeReturns(), BarrierPos: -1},
				{Args: []*core.Type{streamKind, pure.TBytes, core.TMap}, Impl: core.Go(writeBytesOptsHandler), Returns: []*core.Type{streamKind}, BarrierPos: -1},
				{Args: []*core.Type{streamKind, pure.TBytes}, Impl: core.Go(writeBytesHandler), Returns: []*core.Type{streamKind}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, core.TString, core.TMap}, Impl: core.Go(writeOptsHandler), Returns: []*core.Type{core.TPathon}, ReturnsFn: writeEncMirror(2), BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, core.TAny, core.TMap}, Impl: core.Go(writeAnyOptsHandler), Returns: []*core.Type{core.TPathon}, ReturnsFn: writeReturns(), BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, core.TString}, Impl: core.Go(writeHandler), Returns: []*core.Type{core.TPathon}, ReturnsFn: writeReturns(), BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, core.TAny}, Impl: core.Go(writeAnyHandler), Returns: []*core.Type{core.TPathon}, ReturnsFn: writeReturns(), BarrierPos: -1},
				{Args: []*core.Type{streamKind, core.TString, core.TMap}, Impl: core.Go(writeOptsHandler), Returns: []*core.Type{streamKind}, BarrierPos: -1},
				{Args: []*core.Type{streamKind, core.TAny, core.TMap}, Impl: core.Go(writeAnyOptsHandler), Returns: []*core.Type{streamKind}, BarrierPos: -1},
				{Args: []*core.Type{streamKind, core.TString}, Impl: core.Go(writeHandler), Returns: []*core.Type{streamKind}, BarrierPos: -1},
				{Args: []*core.Type{streamKind, core.TAny}, Impl: core.Go(writeAnyHandler), Returns: []*core.Type{streamKind}, BarrierPos: -1},
				// File-handle writes return the handle (for threading); a Bytes
				// payload writes verbatim, {offset} positions the write.
				{Args: []*core.Type{handleType, core.TAny, core.TMap}, Impl: core.Go(writeHandleImpl), Returns: []*core.Type{handleType}, BarrierPos: -1},
				{Args: []*core.Type{handleType, core.TAny}, Impl: core.Go(writeHandleImpl), Returns: []*core.Type{handleType}, BarrierPos: -1},
				// Mmap-region writes splice into the map in place ({offset}),
				// returning the region.
				{Args: []*core.Type{mmapType, core.TAny, core.TMap}, Impl: core.Go(writeMmapImpl), Returns: []*core.Type{mmapType}, BarrierPos: -1},
				{Args: []*core.Type{mmapType, core.TAny}, Impl: core.Go(writeMmapImpl), Returns: []*core.Type{mmapType}, BarrierPos: -1},
			},
		},
		streamHandle("stdin"),
		streamHandle("stdout"),
		streamHandle("stderr"),
		{
			// script-args (exported as IO.args) returns the host-installed
			// script positional arguments — everything after the script
			// path on the CLI — as a List of Strings; an empty list when
			// the host set none (REPL, -e, embedded). The inner name is
			// NOT "args", which keeps it clear of the kernel's `args`, the
			// word a function body reads its own arguments with; build
			// (io.go) renames it on export.
			Name: "script-args",
			Signatures: []core.Signature{{
				Args:    []*core.Type{},
				Impl:    core.Go(scriptArgsHandler),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}},
		},
		{
			// env (exported as IO.env) reads ONE environment variable by
			// name, yielding its value or none. "" is a real value distinct
			// from unset, which is why a missing name is none rather than ""
			// — a program testing `is None` can tell the difference.
			//
			// No host installation reads as "nothing is set", NOT as the
			// real process environment: the runtime never reaches for
			// ambient state the host did not hand it.
			//
			// The whole-environment snapshot is a SEPARATE word (env-all)
			// rather than the 0-arg overload design/CLI-PROGRAMS.0.md §3
			// sketched. The overload was originally impossible — a 0-arg
			// signature won unconditionally on a module export and made the
			// arg-taking ones unreachable (NUR035, since fixed in the engine:
			// a paren expression resolving to a function word no longer
			// induces a call, so a mixed-arity export is dispatchable —
			// lang/spec/fn-value.tsv §4 pins it). The two words stay because
			// the split is better in its own right: each arity is a named,
			// separately describable word rather than one name whose meaning
			// flips with the argument count, and `env-all`'s cost — enumerating
			// the whole environment — is visible at the call site. §3's shape
			// is available again if that judgement is ever revisited.
			Name: "env",
			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TString},
				Impl:    core.Go(envLookupHandler),
				Returns: []*core.Type{core.TAny}, ReturnsFn: check.ReturnsDynUnion(core.TString, core.TNone), BarrierPos: -1,
			}},
		},
		{
			// read-line (exported as IO.read-line) yields the next line of a
			// stream or File handle without its terminator, or none at EOF.
			//
			// none rather than "" at EOF is what makes the filter loop
			// terminate: "" is a legitimate line (a blank one), so a caller
			// must be able to tell an empty line from no more lines. A final
			// line with no trailing newline IS a line — dropping it would lose
			// data from every file an editor left unterminated.
			//
			// Two signatures, no 0-arg convenience form meaning "stdin": the
			// stream is always named, so a filter loop reads the same whether
			// its input is stdin or a file, and switching between them is one
			// token. (Such a form was also unreachable when this shipped —
			// a 0-arg signature won unconditionally on a module export,
			// NUR035, since fixed in the engine.)
			Name: "read-line",
			Signatures: []core.Signature{
				{
					Args:    []*core.Type{streamKind},
					Impl:    core.Go(readLineHandler),
					Returns: []*core.Type{core.TAny}, ReturnsFn: check.ReturnsDynUnion(core.TString, core.TNone), BarrierPos: -1,
				},
				{
					Args:    []*core.Type{handleType},
					Impl:    core.Go(readLineHandler),
					Returns: []*core.Type{core.TAny}, ReturnsFn: check.ReturnsDynUnion(core.TString, core.TNone), BarrierPos: -1,
				},
			},
		},
		{
			// is-tty (exported as IO.is-tty) reports whether a stream is a
			// terminal. Per-stream because the interesting cases are
			// asymmetric: stdout piped while stderr is still a terminal is the
			// normal shape of a program in a pipeline.
			//
			// NOT `tty?`, which design/CLI-PROGRAMS.0.md §5 specifies: `?` is
			// rejected in a word name outright (core/go/word_name.go), whose doc
			// names the reason and the alternative — "the Lisp/Scheme/Ruby `?`
			// predicate suffix is NOT allowed; predicates use the `is-` prefix
			// convention instead". `is-finite` / `is-inf` / `is-nan` are the
			// shipped precedents.
			//
			// No probe installed answers false, which is what makes this
			// hermetic in the spec suite and honest under a profile that
			// uninstalls the terminal scope.
			Name: "is-tty",
			Signatures: []core.Signature{{
				Args:    []*core.Type{streamKind},
				Impl:    core.Go(ttyHandler),
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
			}},
		},
		{
			// exit (exported as IO.exit) asks the DRIVER to terminate with a
			// status. It raises the reserved `boru/exit` control error rather
			// than calling os.Exit: the runtime does not own the process, and
			// an embedded host must be able to decide for itself (it reads the
			// code back with lang.ExitCode). The CLI, a built binary, and
			// `boru test` each recognise it; a sub-engine boundary converts it
			// to an ordinary error so a sandbox cannot terminate its host.
			//
			// The range is 0..125, the shell convention: 126/127 mean
			// "found but not executable" / "not found", and 128+n means
			// "killed by signal n". A program that returns one of those is
			// lying about how it died, so they are declined at the call.
			Name: "exit",
			Signatures: []core.Signature{{
				Args:      []*core.Type{core.TInteger},
				Impl:      core.Go(exitHandler),
				ReturnsFn: exitCodeMirror(),
				Returns:   []*core.Type{}, BarrierPos: -1,
			}},
		},
		{
			// env-all (exported as IO.env-all) snapshots every visible
			// variable as a Map — the enumerating half of EnvOps, and the
			// only witness for `printenv` with no arguments. 0-arg only,
			// exactly like script-args.
			Name: "env-all",
			Signatures: []core.Signature{{
				Args:    []*core.Type{},
				Impl:    core.Go(envAllHandler),
				Returns: []*core.Type{core.TMap}, BarrierPos: -1,
			}},
		},
		{
			Name: "trace",
			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TList},
				Impl:    core.Go(core.TraceHandler),
				Returns: []*core.Type{core.TAny}, BarrierPos: -1,
			}},
		},
		{
			Name: "folder",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TOptions, core.TPathon}, Impl: core.Go(folderOptsHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon}, Impl: core.Go(folderHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			},
		},
		{
			// stat returns a FileInfo record (or none when absent). The
			// target is a Pathon; an optional map carries {follow, resolve}.
			Name: "stat",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TMap}, Impl: core.Go(statImpl(true)), Returns: []*core.Type{core.TAny}, ReturnsFn: statShapeReturns(fileType), BarrierPos: -1},
				{Args: []*core.Type{core.TPathon}, Impl: core.Go(statImpl(false)), Returns: []*core.Type{core.TAny}, ReturnsFn: statShapeReturns(fileType), BarrierPos: -1},
			},
		},
		{
			// move renames/moves src to dst (both Pathon), returning dst.
			// {overwrite:false} declines an existing destination.
			Name: "move",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TPathon, core.TMap}, Impl: core.Go(moveOptsHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, core.TPathon}, Impl: core.Go(moveHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
			},
		},
		{
			// copy copies src to dst (both Pathon), returning dst.
			// {recursive:true} copies a directory tree.
			Name: "copy",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TPathon, core.TMap}, Impl: core.Go(copyOptsHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, core.TPathon}, Impl: core.Go(copyHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
			},
		},
		{
			// link creates a link at dst referring to src (both Pathon) — a
			// symbolic link by default, a hard link with {hard:true}. Returns dst.
			Name: "link",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TPathon, core.TMap}, Impl: core.Go(linkOptsHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, core.TPathon}, Impl: core.Go(linkHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
			},
		},
		{
			// watch subscribes to change events on a Pathon (a file, a
			// directory's direct children, or — with {recursive:true} — the
			// whole subtree) and runs the body once per event with the {op,
			// path} record on the stack. {match:"glob"} filters events by
			// path; the coalesced overflow marker always gets through.
			// Returns a Watcher.
			Name: "watch",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TList, core.TMap}, NoEvalArgs: map[int]bool{1: true}, Impl: core.Go(watchOptsImpl), Returns: []*core.Type{watcherType}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, core.TList}, NoEvalArgs: map[int]bool{1: true}, Impl: core.Go(watchImpl), Returns: []*core.Type{watcherType}, BarrierPos: -1},
			},
		},
		{
			// unwatch stops a Watcher, releasing the subscription.
			Name: "unwatch",
			Signatures: []core.Signature{
				{Args: []*core.Type{watcherType}, Impl: core.Go(unwatchImpl), Returns: []*core.Type{}, BarrierPos: -1},
			},
		},
		{
			// open acquires a stateful File handle on a Pathon. The options
			// map carries {mode:read|write|append|rw, create, exclusive,
			// truncate, perm}; the default is a read-only open.
			Name: "open",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TMap}, Impl: core.Go(openImpl), Returns: []*core.Type{handleType}, ReturnsFn: openModeMirror(handleType), BarrierPos: -1},
				{Args: []*core.Type{core.TPathon}, Impl: core.Go(openImpl), Returns: []*core.Type{handleType}, BarrierPos: -1},
			},
		},
		{
			// seek moves a File handle's cursor to n, relative to
			// {from:start|current|end} (default start), and returns the new
			// absolute offset.
			Name: "seek",
			Signatures: []core.Signature{
				{Args: []*core.Type{handleType, core.TInteger, core.TMap}, Impl: core.Go(seekImpl), Returns: []*core.Type{core.TInteger}, BarrierPos: -1},
				{Args: []*core.Type{handleType, core.TInteger}, Impl: core.Go(seekImpl), Returns: []*core.Type{core.TInteger}, BarrierPos: -1},
			},
		},
		{
			// flush syncs a File handle to its backend or flushes a writable
			// Mmap region's changes, returning the handle (polymorphic).
			Name: "flush",
			Signatures: []core.Signature{
				{Args: []*core.Type{handleType}, Impl: core.Go(flushImpl), Returns: []*core.Type{handleType}, BarrierPos: -1},
				{Args: []*core.Type{mmapType}, Impl: core.Go(flushImpl), Returns: []*core.Type{mmapType}, BarrierPos: -1},
			},
		},
		{
			// close releases a resource handle — a File, Watcher, Lock, or
			// Mmap. TYPED sigs (not one TAny) keep dispatch unambiguous under
			// forward collection and give a static type error for a
			// non-resource; the handler type-switches over all four.
			Name: "close",
			Signatures: []core.Signature{
				{Args: []*core.Type{handleType}, Impl: core.Go(closeImpl), Returns: []*core.Type{}, BarrierPos: -1},
				{Args: []*core.Type{watcherType}, Impl: core.Go(closeImpl), Returns: []*core.Type{}, BarrierPos: -1},
				{Args: []*core.Type{lockType}, Impl: core.Go(closeImpl), Returns: []*core.Type{}, BarrierPos: -1},
				{Args: []*core.Type{mmapType}, Impl: core.Go(closeImpl), Returns: []*core.Type{}, BarrierPos: -1},
			},
		},
		{
			// lock takes an advisory lock on a Pathon — {shared:true} for a
			// read lock, {block:false} to return `none` on contention instead
			// of waiting. Returns a Lock (or none).
			Name: "lock",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TMap}, Impl: core.Go(lockImpl), Returns: []*core.Type{core.TAny}, ReturnsFn: check.ReturnsDynUnion(lockType, core.TNone), BarrierPos: -1},
				{Args: []*core.Type{core.TPathon}, Impl: core.Go(lockImpl), Returns: []*core.Type{core.TAny}, ReturnsFn: check.ReturnsDynUnion(lockType, core.TNone), BarrierPos: -1},
			},
		},
		{
			// unlock releases an advisory Lock (the Lock-specific twin of the
			// polymorphic close).
			Name: "unlock",
			Signatures: []core.Signature{
				{Args: []*core.Type{lockType}, Impl: core.Go(unlockImpl), Returns: []*core.Type{}, BarrierPos: -1},
			},
		},
		{
			// mmap maps a file's bytes into a Mmap region; {offset, length,
			// writable} shape the mapping. read/write/flush/close drive it.
			Name: "mmap",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TMap}, Impl: core.Go(mmapImpl), Returns: []*core.Type{mmapType}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon}, Impl: core.Go(mmapImpl), Returns: []*core.Type{mmapType}, BarrierPos: -1},
			},
		},
		{
			// mount installs a filesystem as the host FileOps; unmount
			// restores the previous one. A handler MAP is the boru→FileOps
			// bridge; a Pathon (a ".zip" path or {zip:true}) mounts a
			// read-only ZIP archive, or a copy-on-write overlay over it with
			// {writable:true}. See mount.go for both contracts.
			Name: "mount",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TMap}, Impl: core.Go(func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					return doMountWord(a, r)
				}), Returns: []*core.Type{}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon, core.TMap}, Impl: core.Go(func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					return doMountZipWord(a, r, a[1])
				}), Returns: []*core.Type{}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon}, Impl: core.Go(func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					return doMountZipWord(a, r, core.Value{})
				}), Returns: []*core.Type{}, BarrierPos: -1},
			},
		},
		{
			Name: "unmount",
			Signatures: []core.Signature{
				{Args: []*core.Type{}, Impl: core.Go(func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					return doUnmountWord(a, r)
				}), Returns: []*core.Type{}, BarrierPos: -1},
			},
		},
		{
			// temp creates a unique temp file (or directory with {dir:true}),
			// optionally inside {in:Pathon} named {prefix}…{suffix}, and
			// returns its Pathon. The options map is REQUIRED ({} for the
			// defaults): a 0-arg sig on a module word would fire eagerly on
			// the dot-access value path before forward collection, stranding
			// the options (the execFnDefLiteral data-vs-call gate).
			Name: "temp",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TMap}, Impl: core.Go(tempOptsHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
			},
		},
		{
			// space reports the volume holding a Pathon: {total free
			// available bsize type}. Numbers are backend-defined (the mem
			// filesystem reports a synthetic volume).
			Name: "space",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon}, Impl: core.Go(spaceHandler), Returns: []*core.Type{core.TMap}, ReturnsFn: spaceShapeReturns(), BarrierPos: -1},
			},
		},
		{
			// touch creates a Pathon if absent and applies metadata options
			// {mode, mtime, atime, size} (folding chmod/utimes/truncate).
			// Returns the path.
			Name: "touch",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TPathon, core.TMap}, Impl: core.Go(touchOptsHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
				{Args: []*core.Type{core.TPathon}, Impl: core.Go(touchHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
			},
		},
	}
}

// wordExtensions builds the WORD-EXTENSION clones the boru:io module exports
// for the core `list` and `remove` words: after `import "boru:io"` the bare
// words gain a Pathon overload so `list somePath` enumerates a directory and
// `remove somePath` deletes a filesystem path — polymorphism over the existing
// verbs rather than a separate IO.list / IO.remove.
//
// These anchor on Pathon, a KERNEL-owned type. The ownership-anchor rule
// (requireOwnedAnchor, core/go/word_extend.go) admits a core-word extension
// only when each tuple carries a nominal type its author owns, and checks a
// host-built clone against the owner it declares; boru:io ships and versions
// WITH the kernel, so it declares core.OwnerKernel here. The core `list` /
// `remove` sigs match only Map/ResourceEntity/List, disjoint from Pathon, so
// dispatch is unambiguous. listHandler closes over fileType so a
// `list p {detail:true}` record's `type` field is an IO.FileType atom.
func wordExtensions(fileType *core.Type) []core.FnDefInfo {
	listImpl := func(hasOpts bool) func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
		return func(a []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
			return listHandler(a, r, fileType, hasOpts)
		}
	}
	return []core.FnDefInfo{
		core.NewWordExtension(core.OwnerKernel, "list", []core.Signature{
			{Args: []*core.Type{core.TPathon, core.TMap}, Impl: core.Go(listImpl(true)), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TPathon}, Impl: core.Go(listImpl(false)), Returns: []*core.Type{core.TList}, BarrierPos: -1},
		}),
		core.NewWordExtension(core.OwnerKernel, "remove", []core.Signature{
			{Args: []*core.Type{core.TPathon, core.TMap}, Impl: core.Go(ioRemoveOptsHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
			{Args: []*core.Type{core.TPathon}, Impl: core.Go(ioRemoveHandler), Returns: []*core.Type{core.TPathon}, BarrierPos: -1},
		}),
	}
}

// scriptArgsHandler renders the host-installed script arguments
// (SetHostScriptArgs) as a List of Strings. No host installation reads
// as an empty list — a script can always iterate IO.args.
func scriptArgsHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	hostArgs := praxis.HostScriptArgs(r)
	vals := make([]core.Value, len(hostArgs))
	for i, a := range hostArgs {
		vals[i] = core.NewString(a)
	}
	return []core.Value{core.NewList(vals)}, nil
}

// envLookupHandler reads one environment variable. Unset (or denied by the
// policy, or no host installation) is none — never "", which is a legal
// value a caller must be able to distinguish.
func envLookupHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	name, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruErrorAt("env_error", "env: name must be a String", "env", args[0].Pos())
	}
	ops := praxis.HostEnvOps(r)
	if ops == nil {
		return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
	}
	v, ok := ops.Get(name)
	if !ok {
		return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
	}
	return []core.Value{core.NewString(v)}, nil
}

// envAllHandler snapshots every visible variable as a Map, sorted by name.
// Uninstalled or fully denied reads as an empty Map, so a caller can iterate
// unconditionally — the same contract IO.args offers with its empty list.
func envAllHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	om := core.NewOrderedMap()
	if ops := praxis.HostEnvOps(r); ops != nil {
		names := ops.All()
		sort.Strings(names)
		for _, n := range names {
			if v, ok := ops.Get(n); ok {
				om.Set(n, core.NewString(v))
			}
		}
	}
	return []core.Value{core.NewMap(om)}, nil
}

// exitHandler raises the reserved exit control error. It never returns a
// value: the whole point is that execution stops here and the driver
// decides what the status means.
// validateExitCode is exitHandler's PURE prefix: the two compile failures
// decidable from the code VALUE alone. Split out so the check-mode
// mirror can run exactly this and nothing else — the handler's tail
// raises the boru/exit CONTROL error, which is how `exit` works and
// must never be mirrored as a program fault.
func validateExitCode(v core.Value, r *core.Registry) error {
	code, err := v.AsConcreteInteger()
	if err != nil {
		return r.BoruErrorAt("exit_error", "exit: code must be an Integer",
			"exit", v.Pos())
	}
	if code < 0 || code > 125 {
		return r.BoruErrorHintAt("exit_error",
			"exit: code must be 0..125", "exit",
			"126 and 127 are reserved for the shell (not executable / not found) "+
				"and 128+n means killed by signal n — a program that returns one "+
				"of those misreports how it died", v.Pos())
	}
	return nil
}

// exitCodeMirror flags an out-of-range literal exit code at check time.
// The gate is the ordinary concrete one (a scalar has no interior, so
// DeepConcrete and IsConcrete agree here), and the validator stops
// before the control-error raise.
func exitCodeMirror() core.ReturnsFunc {
	return check.MirrorReturns("exit", check.DeepConcreteOptions,
		func(args []core.Value, r *core.Registry) error { return validateExitCode(args[0], r) },
		check.ReturnsStatic())
}

// openModeMirror flags an unknown {mode:} at check time by running
// openOptsFromMap — doOpenWord's own first step, and a pure one (it
// reads the options map and returns OpenOpts; it touches no file) —
// wrapped exactly as the handler wraps it.
func openModeMirror(result *core.Type) core.ReturnsFunc {
	// Gated at the OPTIONS argument, not the target: open's signature is
	// [Pathon, Map], and doOpenWord rejects an unknown mode from the map
	// alone, before it touches the path. Gating position 0 declined a
	// computed path with a literal {mode:'bogus'} for no reason (PR #348
	// review). The gate still declines any DYNAMIC operand, so an
	// optimistically-matched target cannot pull this model onto a call
	// the runtime dispatches elsewhere.
	return check.MirrorReturns("open", check.DeepConcreteOptionsAt(1),
		func(args []core.Value, r *core.Registry) error {
			// DeepConcreteOptionsAt(1) has already required an operand at
			// index 1, so the short-args case cannot reach the validator.
			if _, err := openOptsFromMap(args[1]); err != nil {
				return r.BoruError("open_error", fmt.Sprintf("open: %v", err), "open")
			}
			return nil
		},
		check.ReturnsStatic(result))
}

func exitHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if err := validateExitCode(args[0], r); err != nil {
		return nil, err
	}
	code, _ := args[0].AsConcreteInteger()
	return nil, core.NewExitError(code, r.Source, args[0].Pos())
}
