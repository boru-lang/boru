// Package lang is the boru language: every word, the loadable modules
// (boru:io, boru:net, boru:math-util and the rest), and the entry points a
// Go program uses to run boru source, check it, and add words of its own.
//
// # Use
//
//	b, err := lang.New()
//	if err != nil {
//		return err
//	}
//	out, err := b.Run(`1 add 2`) // out is []any{int64(3)}
//
// [Boru.Run] parses the source, runs it, and returns what the program left
// on the stack: integers and strings as Go values, anything else as its
// printed text. [Boru.RunInterpValues] returns the values themselves, and
// core.ToNative turns one into Go data. [Boru.Check] reads a program
// without running it and reports, with positions, what its words'
// signatures say would fail. [Boru.Register] adds a word written in Go,
// [Boru.DefineType] and its siblings a type, and [Boru.SetOutput] sets the
// writer print writes to.
//
// # On a host engine
//
// A CLI built on github.com/boru-lang/boru/host/go takes the language as
// three pieces, in the engine's options:
//
//	eng, err := host.New(host.Options{
//		Install: lang.Sets(),
//		Grant:   []host.Set{lang.Grant(p)},
//		Modules: lang.Modules,
//		In:      os.Stdin, Out: os.Stdout, Err: os.Stderr,
//	})
//
// [Sets] are the language's words, and the loader of the modules a file
// holds. [Grant] gives a program the process's files, the data formats, a
// reader over its input and a table store, each under the policy p.
// [Modules] resolves every module boru has, as the policy of the registry
// that imports allows. The engine declares the host's own words, which a
// module's body has as the program does, bounds a run, checks a program
// before it runs and holds a session. [New] is the same construction in
// one call, on the process's streams.
//
// # What a program can reach
//
// The language has words that read and write files, fetch over HTTP and
// open SQLite databases, and with no policy every one of them runs, with
// the access the process has. A host that runs a program it did
// not write passes a policy in [Options].Policy — a built-in profile from
// policy.Load ("sandbox", "compute", "read-only" and others) or its own —
// and the engine, the module resolver and each capability consult it
// before they act. Two capabilities are the other way round: a program
// sees no environment variables unless [Options].Env hands it a view, and
// every stream reports that it is no terminal unless [Options].Streams
// installs a probe. The capabilities themselves — files
// ([Boru.SetFileOps]), the clock ([Boru.SetClock]) and HTTP
// ([Boru.SetHTTPOps]) — can be replaced, to confine them or to stub them
// in tests.
//
// # Limits
//
// A run meets its bounds as an error, never as the end of the host's
// process. [Options].Steps caps the steps each scope of a run takes
// (core.DefaultStepLimit when zero), and past it the run ends with an
// evaluation_limit error; [RunOptions].Steps caps the steps of the whole
// run, every scope's together (none when zero), and [RunOptions].Depth and
// [RunOptions].Stack how deep its evaluations nest; [Options].Tape bounds how far the run's tape
// grows (tape_exhausted); and the kernel's own counts — of nesting, of
// recursion, of a value's depth — refuse a program past them with an
// evaluation_limit error. Each of them holds in a module's body as in the
// program that imports it. Memory has no bound of its own: a host that
// must bound it runs programs in a process of its own, under the system's
// limit.
//
// # Concurrency
//
// An instance is not safe for concurrent use: Run and Check both change
// it. Give each goroutine its own instance from [New]; instances share
// nothing a program writes, and the package's tests run several at once
// under the race detector.
//
// # Packages
//
// The sub-packages are for hosts that go further: native holds the words
// and the registry they are installed on, policy the permission profiles,
// capabilities the host interfaces (FileOps, Clock, HTTPOps), and modules
// the loadable modules. The source formatter is
// github.com/boru-lang/boru/pure/go/formatter.
package lang
