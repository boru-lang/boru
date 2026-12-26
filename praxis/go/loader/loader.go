// Package loader is how a program reaches the modules a file holds: the
// two module hooks of the kernel (core.ModuleRegistry) that the module
// words (pure.InstallModule) leave to the host, because finding and
// reading a file is an effect.
//
//   - Modules.Loader finds and reads what `import` names by a reference
//     other than `boru:<name>`: a path ("./lib.boru", "/abs/lib.boru"), a
//     data file (.json, .jsonic, .csv, .tsv), which it reads as a value,
//     or a bare module name, which it looks for under .boru/ from the
//     importing file's directory up. It refuses an import cycle
//     (import_cycle), a chain of imports MaxImportDepth deep
//     (evaluation_limit), and an import the policy refuses.
//   - Modules.NewBody makes the registry a module body runs on
//     ([Host.Body]): one the host builds as it builds the program's
//     ([Host.NewRegistry]), holding what its importer holds and no more —
//     the importer's file operations and formats, its clock and HTTP
//     transport, the slots the host names ([Host.Inherited]), a table
//     store where the importer has one, its policy, its streams and the
//     hooks that observe its run.
//
// [Install] gives a registry both, and a module body's registry takes
// them from its importer (core's InheritConfig), so a module imports as
// the program does. [Resolve] loads a module by its reference, as
// `import` does, without binding its exports: `describe` reads a module
// so. The language layer (lang/go) installs the loader on every registry
// it builds, with a default registry of its own as a body's.
//
// A module body is not the only code of a program's that runs on a
// registry of its own: a module written in boru runs on a home
// (praxis/go/bodymod), boru:debug's Debug.disasm compiles its body on one,
// and boru:test replays a failing generator on one. Each is a registry
// built for an importing program, and each must hold that program's
// policy, or the program does there what its policy refuses it. [Host.Body]
// is the one builder of such a registry, and a host gives it to those
// modules as it gives it to the module words.
//
// A sandbox (praxis/go/modules/vm) is a registry a program's code runs on
// too, under a policy narrower than the program's, and built by the host
// as a program's is: with the host's own file operations, streams, clock
// and transport. [Lend] puts in their place what the registry that runs
// the sandbox reaches, so a sandbox reaches no more than the program that
// runs it.
package loader

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	"github.com/boru-lang/boru/praxis/go/policy"
	format "github.com/boru-lang/boru/pure/format/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// Host is what the loader takes from the host that installs it.
type Host struct {
	// NewRegistry builds the registry a module body runs on: a registry of
	// its own, with the words a program has, built as the host builds the
	// program's. Without it a module body is refused (module_error), and
	// the loader reads only data files. Body gives what it builds the
	// importer's capabilities and policy; nothing else may run a program's
	// code on a registry this builds.
	NewRegistry func() (*core.Registry, error)
	// Inherited names the capability slots a module body takes from its
	// importer, beside the file operations, formats, clock, HTTP transport
	// and policy it always
	// takes: the backends a body must reach as the importing program does
	// (the one reader over the input, a terminal, the environment). It is
	// read for each body, so a slot named after Install is inherited too.
	// Each slot's value is the policy-wrapped view its installer put
	// there, so inheriting it widens nothing a policy allows; a slot the
	// importer has not is one the body has not either, whatever
	// NewRegistry put there. Nil names none.
	Inherited func() []string
}

// Install gives r the loader of the modules a file holds
// (r.Modules.Loader) and, when h has a NewRegistry, the registry a module
// body runs on (r.Modules.NewBody).
func Install(r *core.Registry, h Host) {
	r.Modules.Loader = files{}
	if h.NewRegistry != nil {
		r.Modules.NewBody = h.Body
	}
}

// inherited answers the slots h.Inherited names, or none.
func (h Host) inherited() []string {
	if h.Inherited == nil {
		return nil
	}
	return h.Inherited()
}

// slots names the capability slots a body takes from its importer: the
// ones the host names, and before them two no host need name. A host
// freezes a run's time with its clock (praxis.SetHostClock) and pins or
// confines what a fetch reaches with its HTTP transport
// (praxis.SetHostHTTPOps), each on the program's registry; a body with
// the wall clock, or the default transport, would be outside both.
func (h Host) slots() []string {
	return append([]string{praxis.CapClock, praxis.CapHTTPOps}, h.inherited()...)
}

// Body builds the registry that code of parent's program runs on: the
// kernel's Modules.NewBody, which pure's module words call for a module's
// body, and the builder a host gives each module that runs a program's
// code on a registry of its own (a home of praxis/go/bodymod's,
// boru:debug's Debug.disasm, boru:test's replay). It is the host's
// registry (h.NewRegistry) with the host capabilities of parent, the
// registry that runs the code, and no others: parent's file operations
// and the memory overlay over them, its clock and HTTP transport, the
// slots h.Inherited names, its formats and extensions, a table store of
// its own where parent has one, its policy, its streams and the hooks
// that observe its run. What
// h.NewRegistry gave the registry of its own, and parent has not — a
// table store or formats that parent's policy leaves out, a reader over
// the process's input — it loses, so the code reaches what its program
// reaches. The module words give a body the rest of what it takes from
// its importer: the type counter, the parser, the base directory and the
// module configuration.
func (h Host) Body(parent *core.Registry) (*core.Registry, error) {
	modReg, err := h.NewRegistry()
	if err != nil {
		return nil, fmt.Errorf("module init: %w", err)
	}
	// Inherit host-installed capabilities so the module body can read
	// files, encode/decode formats, and query the SQLite store using
	// the same backends as the parent registry.
	if ops := praxis.HostFileOps(parent); ops != nil {
		praxis.SetHostFileOps(modReg, ops)
	}
	mem, ok, err := parent.Capabilities.Get(praxis.CapMemFileOps)
	if err != nil {
		return nil, err
	}
	if ok {
		if err := modReg.Capabilities.Set(praxis.CapMemFileOps, mem); err != nil {
			return nil, err
		}
	}
	lend(modReg, parent, h.slots())
	// The policy rides into the module body (NUR079). Without this the
	// sub-registry has no CapPolicy, and HostPolicy(modReg) returns nil —
	// which every gate that resolves the policy itself reads as
	// allow-everything. The result was a bypass by relocation: a gated
	// call declined at top level was permitted one file deeper, defeating
	// the shipped `sandbox` / `read-only` / `compute` profiles and an
	// explicit `--deny`.
	//
	// The capability-wrapping gates (fileops, and anything else installed
	// through a SetHostX hook) were never part of the hole: they inherit
	// the parent's ALREADY-WRAPPED backend by pointer above, so their
	// enforcement rode along. The hole was confined to the gates that call
	// HostPolicy(r) at dispatch — `modules.import` and the network words
	// among them — which is why moving an `import "boru:net"` into a file
	// module let its fetch through while a file write in the same body
	// stayed declined.
	//
	// Set AFTER the SetHostX inheritance above, deliberately: those hooks
	// auto-wrap with HostPolicy(r) when one is present, so installing the
	// policy first would wrap the parent's already-permissioned backend a
	// second time. One wrap, one decision, one compile failure message.
	praxis.SetHostPolicy(modReg, praxis.HostPolicy(parent))
	// The hooks that observe the run ride with the streams (lend): the
	// body's rows report to the importer's coverage run, its warnings to
	// the importer's hook, and its IDs come from the importer's stream.
	// When the importer models its effects — a check pass, or a body a
	// check pass runs — the body's output goes nowhere (pure's
	// RunModuleBodyCover models the rest), so a body that prints at load
	// draws nothing during check. Input stays real: the modelling covers
	// writes.
	modReg.InheritObserveHooks(parent)
	if parent.Check.IsActive() || parent.Check.ModelsEffects() {
		modReg.Output, modReg.ErrOutput = io.Discard, io.Discard
	}
	return modReg, nil
}

// lend gives child, a registry built for code of parent's program, the
// host capabilities of parent that no policy wraps, in place of the ones
// child was built with: the slots named, parent's formats and extensions,
// a table store only where parent has one, and parent's streams. File
// access and the policy are the caller's to give, since a module body and
// a sandbox take them differently ([Host.Body], [Lend]).
func lend(child, parent *core.Registry, slots []string) {
	// The slots ride into the child by POINTER, so its code resolves the
	// same host backends as the program (the one reader over the input,
	// the boru:tui terminal backend). A slot parent has not is removed:
	// the host's registry may come with one of its own (a default registry
	// reads the process's input), which the code would reach where its
	// program cannot.
	for _, capName := range slots {
		if v, capOK, capErr := parent.Capabilities.Get(capName); capErr == nil && capOK {
			_ = child.Capabilities.Set(capName, v)
			continue
		}
		_, _ = child.Capabilities.Delete(capName)
	}
	// Overlay the parent's host-registered formats and extension mappings
	// onto the child's own defaults so the child's reads resolve custom
	// host formats — and host overrides of the built-ins — exactly as the
	// parent does. Without this, IO.read on a host-registered extension works
	// at top level but silently decodes as text during import. Overlaying
	// (rather than replacing the map) preserves the child's defaults when the
	// parent merely added entries.
	//
	// A parent with no formats, or no extensions, leaves the child none:
	// a policy that uninstalls the scope "formats" empties the parent's
	// slots (iomod.SetHostFormats), and the child's own defaults, which
	// the host's registry was built with before it had a policy, would
	// decode in a module body what the program may not.
	if pf := iomod.HostFormats(parent); pf != nil {
		cf := iomod.HostFormats(child)
		if cf == nil {
			cf = map[string]format.Format{}
			iomod.SetHostFormats(child, cf)
		}
		for n, f := range pf {
			cf[n] = f
		}
	} else {
		_, _ = child.Capabilities.Delete(iomod.CapFormats)
	}
	if pe := iomod.HostExtensions(parent); pe != nil {
		ce := iomod.HostExtensions(child)
		if ce == nil {
			ce = format.DefaultExtensions()
			iomod.SetHostExtensions(child, ce)
		}
		for ext, n := range pe {
			ce[ext] = n
		}
	} else {
		_, _ = child.Capabilities.Delete(iomod.CapExtensions)
	}
	// The table store is the child's own — a table a body reads is stored
	// under its file's name, and two modules' tables must not answer to
	// one name — but only where the parent has a store: a policy that
	// uninstalls the scope "sqlite" empties the parent's slot
	// (praxis/sqlite/go's SetHostStore), and the store the host's
	// registry was built with would answer the child's queries where the
	// program's are refused.
	if _, stored, _ := parent.Capabilities.Get(praxis.CapSQLite); !stored {
		_, _ = child.Capabilities.Delete(praxis.CapSQLite)
	}
	// The child writes and reads where the program does.
	child.Output = parent.Output
	child.ErrOutput = parent.ErrOutput
	child.Input = parent.Input
}

// Lend gives sub, the registry a sandbox runs on, what caller, the
// registry that runs the sandbox, reaches, in place of what sub was built
// with. The host builds sub as it builds a program's registry, under the
// policy the sandbox runs under: with the host's own file operations,
// streams, clock and transport, which are not the ones the program was
// given. A host that confines a program by what it gives it — file
// operations of its own, a transport that pins or refuses, streams it
// captures — and a program that confines itself (`__sys.fs` in memory, a
// mount), confine what the program runs in a sandbox with them:
//
//   - caller's file access as it stands when the sandbox starts
//     (praxis.EffectiveFileOps: the host's file operations, a mount, the
//     program's in-memory or overlay file system, or the overlay a check
//     models a module body's writes in), wrapped under sub's policy, so a
//     file operation in the sandbox passes the sandbox's policy and then
//     whatever caller's passes;
//   - caller's clock and HTTP transport, and the one reader over its
//     input, each by pointer, or none where caller has none;
//   - caller's formats and extensions over sub's, and a table store of
//     sub's own only where caller has one;
//   - caller's streams.
//
// The environment, the script's arguments, the terminal probe and the
// terminal and vault hosts are not lent: a sandbox has the ones sub was
// built with, which for a registry built as a program's is none.
//
// sub's policy is the one its host installed (praxis.HostPolicy): Lend
// must follow it, as every capability a policy wraps must.
func Lend(sub, caller *core.Registry) {
	praxis.SetHostFileOps(sub, praxis.EffectiveFileOps(caller))
	lend(sub, caller, []string{praxis.CapClock, praxis.CapHTTPOps, iomod.CapStdinLines})
}

// files is the loader of the modules `import` reaches by a reference other
// than `boru:<name>` (the kernel's Modules.Loader): a path (isFilePath), a
// data file (isDataFile), and a bare module name, found under .boru/ from
// the importing file's directory up (resolveBareModule).
type files struct{}

func (files) IsPath(ref string) bool { return isFilePath(ref) }

func (files) IsData(r *core.Registry, ref string) bool { return isDataFile(r, ref) }

func (files) Resolve(r *core.Registry, name string) (string, error) {
	return resolveBareModule(r, name)
}

func (files) Load(r *core.Registry, path string) (core.ModuleDesc, error) {
	return loadFileModule(r, path)
}

func (files) Read(r *core.Registry, path string) ([]core.Value, error) {
	return loadDataFile(r, path)
}

// isFilePath returns true if the string looks like a file path
// (starts with "/", "./", or "../", or is absolute — on Windows that
// includes a volume path, `C:/x` or `C:\x`, which would otherwise be
// searched for as a bare module named after the whole path).
func isFilePath(path string) bool {
	return strings.HasPrefix(path, "/") ||
		strings.HasPrefix(path, "./") ||
		strings.HasPrefix(path, "../") ||
		capabilities.IsAbsPath(path)
}

// isDataFile returns true if the path has a data file extension
// (.json, .jsonic, .csv, .tsv) — the formats `import` loads as values.
// Parser-backed formats (ini/xml/yaml/…) are deliberately excluded: they
// are read-only and reached via `read`, not `import`.
func isDataFile(r *core.Registry, path string) bool {
	f := iomod.FormatFromExt(r, path)
	return f == "json" || f == "jsonic" || f == "csv" || f == "tsv"
}

// resolveModuleMain checks for .boru/boru.json in the given directory and
// returns the main file specified there. If the file doesn't exist or has
// no main property, returns "index.boru".
func resolveModuleMain(r *core.Registry, dir string) string {
	data, err := praxis.EffectiveFileOps(r).ReadFile(filepath.Join(dir, ".boru", "boru.json"))
	if err != nil {
		return "index.boru"
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return "index.boru"
	}
	if main, ok := m["main"].(string); ok && main != "" {
		return main
	}
	return "index.boru"
}

// resolveImportPath resolves a file import path. If the registry has a BaseDir
// set (i.e. we are inside a module loaded from a file), relative paths are
// resolved against that directory. Otherwise the path is returned as-is
// (FileOps.ReadFile will resolve it against the process CWD).
// If the resolved path has no file extension, checks .boru/boru.json for a main
// property, falling back to index.boru.
func resolveImportPath(r *core.Registry, path string) string {
	resolved := path
	// capabilities.IsAbsPath, not filepath.IsAbs: on Windows a rooted path
	// (`\proj\.boru\m\index.boru`, what resolveBareModule builds from a
	// rooted BaseDir) is not filepath.IsAbs, and joining it under BaseDir
	// doubled the directory.
	if r.BaseDir != "" && !capabilities.IsAbsPath(path) {
		resolved = filepath.Join(r.BaseDir, path)
	}
	if filepath.Ext(resolved) == "" {
		main := resolveModuleMain(r, resolved)
		resolved = filepath.Join(resolved, main)
	}
	return resolved
}

// resolveBareModule resolves a bare module name (e.g. "foo") by searching for
// .boru/foo/ starting from the importing module's directory (BaseDir) or the
// current working directory, and walking up parent directories, following the
// CommonJS node_modules resolution pattern.
// Checks .boru/boru.json for a main property, falling back to index.boru.
func resolveBareModule(r *core.Registry, name string) (string, error) {
	var startDir string
	if r.BaseDir != "" {
		startDir = r.BaseDir
	} else {
		var err error
		startDir, err = praxis.EffectiveFileOps(r).ResolvePath(".")
		if err != nil {
			return "", fmt.Errorf("import: cannot resolve working directory: %w", err)
		}
	}

	dir := startDir
	for {
		modDir := filepath.Join(dir, ".boru", name)
		main := resolveModuleMain(r, modDir)
		candidate := filepath.Join(modDir, main)
		if _, err := praxis.EffectiveFileOps(r).ReadFile(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("import: module %q not found (searched .boru/%s/ from %s to /)", name, name, startDir)
}

// loadDataFile reads a data file (.json, .jsonic, .csv, .tsv) and returns
// the result as a boru value on the stack. It reads as boru:io's read does
// (iomod.Read), so CSV/TSV files get the same table + SQLite handling as
// the read word.
func loadDataFile(parent *core.Registry, path string) ([]core.Value, error) {
	kind := iomod.FormatFromExt(parent, path)
	if kind == "" {
		return nil, parent.BoruError("import_error", fmt.Sprintf("import: unknown format for %s", path), "import")
	}
	resolved := resolveImportPath(parent, path)
	result, err := iomod.Read(parent, resolved, kind)
	if err != nil {
		return nil, fmt.Errorf("import: %w", err)
	}
	return result, nil
}

// MaxImportDepth is how many file imports may be in progress at once, one
// inside another: the file a program imports, the file that one imports,
// and so on down. A file is a module, and a module is loaded on a registry
// of its own — about 1.1 MB a level — so a chain of imports holds far more
// than the bodies nested in it, and the kernel's count of runs
// (core.DefaultRunDepthLimit) was ten gigabytes away from stopping one
// (NUR537). A hundred is some hundred megabytes, and several times the
// deepest chain a program that means it has.
//
// A cycle never reaches it: a file whose import is in progress is refused
// the moment it is met again (import_cycle). This is the bound on a chain
// that has no end and is not a cycle by name — a directory that is a link
// to itself, a file that writes the next and imports it.
const MaxImportDepth = 100

// enterFileImport marks the import of the file at resolved as in progress
// on r's stack, or refuses it. path is what the loader was given, and what
// a refusal quotes: the path the program wrote, or the file a module's bare
// name resolved to. The refusals:
//
//   - import_cycle, where the file's import is already in progress. A file
//     module is run afresh at every import, so one that is met again while
//     its own body is still running would run that body again, and meet
//     itself again there. The error names the cycle file by file, from the
//     file that is met again round to itself.
//   - evaluation_limit, where MaxImportDepth imports are in progress
//     already. It leaves the run as the kernel's own refusal of a nesting
//     does: the one error, under no file's name.
//
// On nil the caller owes a LeaveImport. The name a file goes by is its
// resolved path, cleaned: what the loader reads. Two paths to one file by
// way of a link are two names — the files are read through the host's file
// capability, which has no notion of a link — and the depth bound is what
// ends a chain made of them.
//
// "In progress" is the kernel's to know (core's nesting_levels.go): the
// chain belongs to the stack that is running the importing bodies, is
// shared by every registry nested on it, starts empty for a timer's body
// and a process, and is handed on to an await branch.
func enterFileImport(r *core.Registry, path, resolved string) error {
	file := filepath.Clean(resolved)
	chain := r.ImportsInProgress()
	for i, inProgress := range chain {
		if inProgress == file {
			return r.BoruErrorHint("import_cycle",
				fmt.Sprintf("import: %q is already being imported — %s",
					path, importTrail(append(chain[i:], file))),
				"import",
				"a file's import runs the file, so a file cannot import itself, directly or through the files it imports; "+
					"move what the files share into a file that imports neither")
		}
	}
	if len(chain) >= MaxImportDepth {
		// The count's refusal, so that it leaves as the one error it is: a
		// hundred imports are on the way out, and each would put its file's
		// name before it (core's RefuseLevel).
		return r.RefuseLevel(
			fmt.Sprintf("import: %q nested %d deep — at most %d imports may be in progress, one inside another: … → %s",
				path, len(chain)+1, MaxImportDepth, importTrail(append(chain[len(chain)-3:], file))),
			"import",
			"each of these files imports the next and none has finished; check for a chain of imports that has no end")
	}
	r.EnterImport(file)
	return nil
}

// importTrail renders files as a trail, in the order they import each
// other.
func importTrail(files []string) string {
	return strings.Join(files, " → ")
}

// loadFileModule reads a file, parses it as boru, and runs it as a module.
// The child module's BaseDir is set to the directory of the loaded file so
// that relative imports inside it resolve correctly.
func loadFileModule(parent *core.Registry, path string) (core.ModuleDesc, error) {
	if parent.ParseFunc == nil {
		return core.ModuleDesc{}, fmt.Errorf("import: parser not configured for file import")
	}
	key := fileModuleKey(path)
	if err := checkFileModuleImport(parent, key); err != nil {
		return core.ModuleDesc{}, err
	}

	resolved := resolveImportPath(parent, path)

	// The file's import is in progress from here until this function
	// returns: its body runs below, and what the body imports is loaded
	// inside it. A file met again on the way is refused before it is read.
	if err := enterFileImport(parent, path, resolved); err != nil {
		return core.ModuleDesc{}, err
	}
	defer parent.LeaveImport()

	data, err := praxis.EffectiveFileOps(parent).ReadFile(resolved)
	if err != nil {
		return core.ModuleDesc{}, fmt.Errorf("import: %w", err)
	}

	parsed, err := parent.ParseFunc(string(data))
	if err != nil {
		return core.ModuleDesc{}, fmt.Errorf("import: parse %s: %w", resolved, err)
	}

	// Temporarily set parent BaseDir / BaseFile / Source so the child
	// module inherits the loaded file's directory, path, and SOURCE
	// TEXT (the module words copy all three; the source is what lets an
	// error raised later inside the module's fns render the module
	// file's excerpt — decision DX report finding 4).
	modDir := filepath.Dir(resolved)
	savedDir, savedFile, savedSrc := parent.BaseDir, parent.BaseFile, parent.Source
	parent.BaseDir = modDir
	parent.BaseFile = resolved
	parent.Source = string(data)
	// Pass the import string + file text as the coverage id/source so a
	// `Test.cover [ import "./mod.boru" … ]` body can report `Test.coverage
	// "./mod.boru"` (the tagging happens BEFORE the body runs, inside the cover
	// variant, and is a no-op unless a coverage run is armed).
	desc, err := pure.RunModuleBodyCover(parent, parsed, path, string(data))
	parent.BaseDir, parent.BaseFile, parent.Source = savedDir, savedFile, savedSrc
	if err != nil {
		return core.ModuleDesc{}, fmt.Errorf("import: %s: %w", resolved, err)
	}
	desc.Ref = path
	desc.Kind = "file"
	desc.File = resolved
	desc.Folder = modDir
	// NUR045: stamp the per-export policy identity as soon as the
	// module's addressable id is known (see StampModuleCallGates) — the
	// key its import was checked under, so one profile entry names the
	// module for both.
	core.StampModuleCallGates(desc.Exports, key)

	// If the module's boru.json declares resources, load them as a
	// "resource" export so they are available as Module.resource.key.
	if err := loadModuleResources(parent, modDir, &desc); err != nil {
		return core.ModuleDesc{}, fmt.Errorf("import: %s: %w", resolved, err)
	}

	return desc, nil
}

// fileModuleKey is the name a file module has for the policy: the ref it is
// imported by, cleaned as a path (policy.CleanPath), keeping the `./` that a
// ref relative to its importer starts with. A rule over refs is matched
// against it, so `allow import where module ["./vetted/**"]` admits
// `./vetted/lib.boru` and not `./vetted/../evil.boru`, which is
// `./evil.boru` — the file the import reads (NUR562). A ref that is clean
// already is its own key.
func fileModuleKey(ref string) string {
	key := policy.CleanPath(ref)
	if strings.HasPrefix(filepath.ToSlash(ref), "./") && key != "." && key != ".." &&
		!strings.HasPrefix(key, "../") && !strings.HasPrefix(key, "/") {
		key = "./" + key
	}
	return key
}

// checkFileModuleImport applies to a FILE module the three policy checks the
// language's resolver of native modules (lang/go/modules' Resolve) applies
// to a native one (NUR079): the modules scope must be
// installed, the `import` op allowed for this module, and the module's own
// subscope not `install: false`. The key is the ref the module is loaded
// under, in clean form (fileModuleKey) — the same one its per-export gates
// carry (StampModuleCallGates), so `modules.scopes."./lib.boru"` names one
// module for both. The check also carries `kind: "file"`, so a profile can
// admit source modules as a class (a module body runs under the importer's
// policy — Host.newBody — so admitting the import widens nothing the body
// could do). No policy is no gate, as everywhere.
//
// A refusal carries its policy code (PolicyRefusal): nothing has run, so the
// coded error is the whole story, and `do [import …] error [dot code]` can
// tell a refused import from a broken one. The scope-level install:false is
// Check's own first step.
func checkFileModuleImport(r *core.Registry, ref string) error {
	pol := praxis.HostPolicy(r)
	if pol == nil {
		return nil
	}
	args := policy.Args{"module": ref, "kind": "file"}
	if err := pol.Check("modules", "import", args); err != nil {
		return praxis.PolicyRefusal(r, "import", err)
	}
	if !pol.Scope("modules").Scopes[ref].Installed() {
		return praxis.PolicyRefusal(r, "import", &policy.Denied{
			Code:    policy.CodeCapabilityNotInstalled,
			Scope:   "modules",
			Op:      "import",
			Profile: pol.Name(),
			Blame:   "modules.scopes." + ref + ".install=false",
			Args:    args,
		})
	}
	return nil
}

// loadModuleResources checks the module's .boru/boru.json for a "resource"
// property (map of key→filename). For each entry it loads the data file
// from the module directory and adds a "resource" export to the descriptor.
func loadModuleResources(r *core.Registry, modDir string, desc *core.ModuleDesc) error {
	data, err := praxis.EffectiveFileOps(r).ReadFile(filepath.Join(modDir, ".boru", "boru.json"))
	if err != nil {
		return nil // no boru.json — nothing to do
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil
	}
	resMap, ok := m["resource"].(map[string]any)
	if !ok || len(resMap) == 0 {
		return nil
	}

	resources := core.NewOrderedMap()
	for key, v := range resMap {
		filename, ok := v.(string)
		if !ok {
			return fmt.Errorf("resource %q: value must be a string filename", key)
		}
		kind := iomod.FormatFromExt(r, filename)
		if kind == "" {
			return fmt.Errorf("resource %q: unsupported file format %q", key, filename)
		}
		filePath := filepath.Join(modDir, filename)
		vals, err := iomod.Read(r, filePath, kind)
		if err != nil {
			return fmt.Errorf("resource %q: %w", key, err)
		}
		if len(vals) > 0 {
			resources.Set(key, vals[0])
		}
	}

	desc.Exports["resource"] = resources
	return nil
}

// Resolve resolves a module reference to its descriptor WITHOUT
// installing its exports, mirroring import's native / bare / file dispatch. It
// lets tooling — notably `boru describe` — load and introspect a module that is
// not one of the resolver's compiled-in builtins ("attempt to load a module if
// unknown"). For a "boru:" reference the registry must have a module Resolver
// installed (r.Modules.Resolver; the language's is lang/go/modules'
// InstallResolver). Data-file references are rejected: they have no exports
// to describe. A path or a bare name is loaded as `import` loads it: the
// module's body runs on the registry r.Modules.NewBody makes (Install gives
// r one).
func Resolve(r *core.Registry, ref string) (core.ModuleDesc, error) {
	if strings.HasPrefix(ref, "boru:") {
		name := strings.TrimPrefix(ref, "boru:")
		if name == "" {
			return core.ModuleDesc{}, fmt.Errorf("empty native module name in %q", ref)
		}
		if r.Modules.Resolver == nil {
			return core.ModuleDesc{}, fmt.Errorf("native module resolver not configured (cannot resolve %q)", ref)
		}
		return r.Modules.Resolver(name, r)
	}
	if isDataFile(r, ref) {
		return core.ModuleDesc{}, fmt.Errorf("%q is a data file, not a module", ref)
	}
	if !isFilePath(ref) {
		resolved, err := resolveBareModule(r, ref)
		if err != nil {
			return core.ModuleDesc{}, err
		}
		return loadFileModule(r, resolved)
	}
	return loadFileModule(r, ref)
}
