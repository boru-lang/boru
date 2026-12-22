// Package io is boru:io, a program's files, streams and environment:
// IO.read and IO.write over a path (a Pathon) or a stream, decoding and
// encoding through the host's formats; the file-system words (stat,
// folder, move, copy, link, touch, temp, space, and the Pathon overloads an
// import gives the bare list and remove); open File handles with seek,
// flush and close; advisory locks, memory maps, mounts and watches; the
// standard streams, read-line and is-tty; the environment (env, env-all)
// and the script's arguments (IO.args); and exit and trace.
//
// It is praxis's, not pure's (design/CLI-BASE-LAYER.0.md §3.3): its words
// reach the file system, the process's streams and its environment, each
// through the capability its host installed on the registry a word runs
// on, and answer to the host's policy. A word reads files through the
// registry's effective file access (praxis.EffectiveFileOps: the host's
// file capability under its policy, or the memory, overlay or mount a
// program put over it), the environment through praxis.HostEnvOps, the
// script's arguments through praxis.HostScriptArgs, and a stream's
// terminal check through praxis.HostStreamProbe.
//
// The package owns three slots of its own, which a host fills before its
// programs run: the format registry a read and a write decode and encode
// with ([SetHostFormats]; the formats themselves are pure/format's, and
// [RegisterFormat] adds one), the map from a file's extension to a
// format's name ([SetHostExtensions]), and the one buffered reader over a
// registry's input that IO.read-line and a read of stdin share
// ([InstallStdinLines]). A read that decodes a table hands it to the
// host's table store, when the host installed one under praxis.CapSQLite,
// so that a query reaches it by the file's name.
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(io.Module())
//
// after which `import "boru:io"` binds IO and gives the bare list and
// remove their Pathon overloads. A registry builds the module at its first
// import, over a home registry of its own that holds the module's words
// and nothing else (pure.ModuleHome), with the module's types — StreamKind,
// FileType, Watcher, File, Lock and Mmap — minted there from the importing
// registry's counter. Its words run on the registry of the program that
// calls them.
package io

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// owner is the module's reference: the mint owner of its home.
const owner = "boru:io"

// newHome makes the module's home: a registry that holds the given
// natives and nothing else. A variable so a test can make it fail
// (design/TEST-SEAMS.10.md).
var newHome = pure.ModuleHome

// Module returns boru:io.
func Module() pure.NativeModule {
	return pure.NativeModule{
		Name:     "io",
		Build:    build,
		Docs:     docs(),
		Examples: examples(),
	}
}

// moduleTypes are the types one build of the module mints: each escapes
// to the importer, as an exported type literal and as the type of the
// values the words return, so each is minted per import from the
// importing registry's counter, never a builtin.
type moduleTypes struct {
	// streamKind tags the stdin, stdout and stderr handles and types the
	// read and write signatures that take a stream, so a stream is
	// type-distinct from a path.
	streamKind *core.Type
	// fileType is the kind field of a stat record: file, dir, symlink or
	// other.
	fileType *core.Type
	// watcher is the live subscription IO.watch returns.
	watcher *core.Type
	// file is the open-file handle IO.open returns (distinct from
	// fileType, the stat record's atom enum).
	file *core.Type
	// lock and mmap are the advisory-lock and memory-map resources
	// IO.lock and IO.mmap return.
	lock *core.Type
	mmap *core.Type
}

// mintTypes mints the module's types into tt.
func mintTypes(tt *core.TypeTable) moduleTypes {
	return moduleTypes{
		streamKind: mintStreamKind(tt),
		fileType:   mintFileType(tt),
		watcher:    mintWatcherType(tt),
		file:       mintFileHandleType(tt),
		lock:       mintLockType(tt),
		mmap:       mintMmapType(tt),
	}
}

// Natives returns the module's words, with its types minted into tt, for
// a host that registers them under their bare names rather than offering
// the module: the language's test harnesses do, to run a program that
// calls read or stat without an import. The words are the module's, not
// the bare list and remove overloads an import adds; the script-argument
// word keeps its inner name, script-args.
func Natives(tt *core.TypeTable) []core.NativeFunc {
	return natives(mintTypes(tt))
}

// build makes boru:io for parent.
func build(parent *core.Registry) (core.ModuleDesc, error) {
	home, err := newHome(owner)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	home.Types.AdoptSeqFrom(parent.Types)
	t := mintTypes(home.Types)
	ns := natives(t)
	if err := pure.RegisterNatives(home, ns...); err != nil { //covergate:allow the natives' names are fixed literals that core.ValidateWordName accepts, the only refusal RegisterNativeFunc records
		return core.ModuleDesc{}, err
	}

	exports := pure.WrapNatives(ns, home)
	// The script-argument word is exported as IO.args. Its inner name is
	// script-args, which keeps it clear of the kernel's `args`, the word a
	// function body reads its own arguments with.
	if w, ok := exports.Get("script-args"); ok {
		exports.Set("args", w)
		exports.Delete("script-args")
	}
	exports.Set("StreamKind", core.NewTypeLiteral(t.streamKind))
	exports.Set("FileType", core.NewTypeLiteral(t.fileType))
	exports.Set("Watcher", core.NewTypeLiteral(t.watcher))
	exports.Set("File", core.NewTypeLiteral(t.file))
	exports.Set("Lock", core.NewTypeLiteral(t.lock))
	exports.Set("Mmap", core.NewTypeLiteral(t.mmap))

	// list and remove are exported as word extensions, not as wrappers
	// under IO: an import adds a Pathon overload to the importer's bare
	// list and remove (design/OPEN-WORDS.0.md), picking these out of the
	// export map by core.IsWordExtension.
	for _, ext := range wordExtensions(t.fileType) {
		exports.Set(ext.Extends, core.NewFunction(ext))
	}

	return pure.NativeDesc(parent, "IO", home, exports), nil
}
