package native

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// The language's half of the module words, which are pure's
// (pure.InstallModule): the registry a module body runs on (newModuleBody,
// the kernel's Modules.NewBody), and the loader of the modules a file holds
// (fileLoader, Modules.Loader) — finding a bare module name, reading and
// running a file, and reading a data file, all effects. pure runs a body
// and binds its exports; Register gives every registry both hooks.

// ModuleInheritedCaps lists host-capability slots that module
// sub-registries inherit by POINTER from their importing parent. A
// host seam (RegisterHostX) appends its key via init() so file/inline
// module bodies resolve the same host backends as the top level; the
// snapshot is taken at import time, so such seams must be registered
// BEFORE the importing program runs (embedders register at startup).
//
// The four slots below are seeded here rather than appended by a module
// builder, precisely because of that ordering rule: they belong to THIS
// package, and a program whose first `import "boru:io"` happens inside a
// module body would otherwise snapshot the list before the io module had
// added them — the body would then read an empty environment, an empty
// argument vector, a stream that is never a terminal, and its own second
// buffer over stdin, while the importing program read the truth.
//
//   - CapStdinLines — the ONE buffered reader over r.Input; a second one
//     would consume the importer's bytes.
//   - CapEnv, CapScriptArgs — a module body is part of the same program
//     and sees the same world (boru:cli renders help wrapped to COLUMNS).
//   - CapStreamProbe — likewise for "is this stream a terminal", which is
//     half of the colour decision.
//
// Each inherited value is the POLICY-WRAPPED view its SetHostX installer
// put there, so inheritance never widens what a profile allows.
var ModuleInheritedCaps = []string{CapStdinLines, CapEnv, CapScriptArgs, CapStreamProbe}

// newModuleBody is the registry a module body runs on (the kernel's
// Modules.NewBody, which pure's module words call): a default registry of
// its own, with the host capabilities of the registry that runs the body —
// its file operations and the memory overlay over them, the slots
// ModuleInheritedCaps lists, its formats and extensions, its policy, its
// streams and the hooks that observe its run. The module words give it
// the rest of what a body takes from its importer: the type counter, the
// parser, the base directory and the module configuration.
func newModuleBody(parent *Registry) (*Registry, error) {
	modReg, err := newSubRegistry()
	if err != nil {
		return nil, fmt.Errorf("module init: %w", err)
	}
	// Inherit host-installed capabilities so the module body can read
	// files, encode/decode formats, and query the SQLite store using
	// the same backends as the parent registry.
	if ops := HostFileOps(parent); ops != nil {
		SetHostFileOps(modReg, ops)
	}
	mem, ok, err := parent.Capabilities.Get(CapMemFileOps)
	if err != nil {
		return nil, err
	}
	if ok {
		if err := modReg.Capabilities.Set(CapMemFileOps, mem); err != nil {
			return nil, err
		}
	}
	// Host seams that opted in (ModuleInheritedCaps) ride into the module
	// sub-registry by POINTER, so a module body resolves the same host
	// backends as the top level (e.g. the boru:tui terminal backend).
	for _, capName := range ModuleInheritedCaps {
		if v, capOK, capErr := parent.Capabilities.Get(capName); capErr == nil && capOK {
			_ = modReg.Capabilities.Set(capName, v)
		}
	}
	// Overlay the parent's host-registered formats and extension mappings
	// onto the child's own defaults so a module body's reads resolve custom
	// host formats — and host overrides of the built-ins — exactly as the
	// parent does. Without this, IO.read on a host-registered extension works
	// at top level but silently decodes as text during import. Overlaying
	// (rather than replacing the map) preserves the child's defaults when the
	// parent merely added entries.
	if pf := HostFormats(parent); pf != nil {
		cf := HostFormats(modReg)
		if cf == nil {
			cf = map[string]Format{}
			SetHostFormats(modReg, cf)
		}
		for n, f := range pf {
			cf[n] = f
		}
	}
	if pe := HostExtensions(parent); pe != nil {
		ce := HostExtensions(modReg)
		if ce == nil {
			ce = DefaultExtensions()
			SetHostExtensions(modReg, ce)
		}
		for ext, n := range pe {
			ce[ext] = n
		}
	}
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
	SetHostPolicy(modReg, HostPolicy(parent))
	// The body writes and reads where its importer does, and the hooks that
	// observe the run ride with the streams: its rows report to the
	// importer's coverage run, its warnings to the importer's hook, and its
	// IDs come from the importer's stream. When the importer models its
	// effects — a check pass, or a body a check pass runs — the body's
	// output goes nowhere (pure's RunModuleBodyCover models the rest), so a
	// body that prints at load draws nothing during check. Input stays
	// real: the modelling covers writes.
	modReg.Output = parent.Output
	modReg.ErrOutput = parent.ErrOutput
	modReg.Input = parent.Input
	modReg.InheritObserveHooks(parent)
	if parent.Check.IsActive() || parent.Check.ModelsEffects() {
		modReg.Output, modReg.ErrOutput = io.Discard, io.Discard
	}
	return modReg, nil
}

// fileLoader is the language's loader of the modules `import` reaches by a
// reference other than `boru:<name>` (the kernel's Modules.Loader): a path
// (isFilePath), a data file (isDataFile), and a bare module name, found
// under .boru/ from the importing file's directory up (resolveBareModule).
type fileLoader struct{}

func (fileLoader) IsPath(ref string) bool { return isFilePath(ref) }

func (fileLoader) IsData(r *Registry, ref string) bool { return isDataFile(r, ref) }

func (fileLoader) Resolve(r *Registry, name string) (string, error) {
	return resolveBareModule(r, name)
}

func (fileLoader) Load(r *Registry, path string) (ModuleDesc, error) {
	return loadFileModule(r, path)
}

func (fileLoader) Read(r *Registry, path string) ([]Value, error) {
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
func isDataFile(r *Registry, path string) bool {
	f := formatFromExt(r, path)
	return f == "json" || f == "jsonic" || f == "csv" || f == "tsv"
}

// resolveModuleMain checks for .boru/boru.json in the given directory and
// returns the main file specified there. If the file doesn't exist or has
// no main property, returns "index.boru".
func resolveModuleMain(r *Registry, dir string) string {
	data, err := EffectiveFileOps(r).ReadFile(filepath.Join(dir, ".boru", "boru.json"))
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
// property, falling back to index.lang.
func resolveImportPath(r *Registry, path string) string {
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
// Checks .boru/boru.json for a main property, falling back to index.lang.
func resolveBareModule(r *Registry, name string) (string, error) {
	var startDir string
	if r.BaseDir != "" {
		startDir = r.BaseDir
	} else {
		var err error
		startDir, err = EffectiveFileOps(r).ResolvePath(".")
		if err != nil {
			return "", fmt.Errorf("import: cannot resolve working directory: %w", err)
		}
	}

	dir := startDir
	for {
		modDir := filepath.Join(dir, ".boru", name)
		main := resolveModuleMain(r, modDir)
		candidate := filepath.Join(modDir, main)
		if _, err := EffectiveFileOps(r).ReadFile(candidate); err == nil {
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
// the result as a boru value on the stack. Uses doRead so CSV/TSV files
// get the same table + SQLite handling as the read word.
func loadDataFile(parent *Registry, path string) ([]Value, error) {
	format := formatFromExt(parent, path)
	if format == "" {
		return nil, parent.BoruError("import_error", fmt.Sprintf("import: unknown format for %s", path), "import")
	}
	resolved := resolveImportPath(parent, path)
	result, err := doRead(parent, resolved, "utf8", format, "lf", nil, SrcPos{})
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
func enterFileImport(r *Registry, path, resolved string) error {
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
func loadFileModule(parent *Registry, path string) (ModuleDesc, error) {
	if parent.ParseFunc == nil {
		return ModuleDesc{}, fmt.Errorf("import: parser not configured for file import")
	}
	key := fileModuleKey(path)
	if err := checkFileModuleImport(parent, key); err != nil {
		return ModuleDesc{}, err
	}

	resolved := resolveImportPath(parent, path)

	// The file's import is in progress from here until this function
	// returns: its body runs below, and what the body imports is loaded
	// inside it. A file met again on the way is refused before it is read.
	if err := enterFileImport(parent, path, resolved); err != nil {
		return ModuleDesc{}, err
	}
	defer parent.LeaveImport()

	data, err := EffectiveFileOps(parent).ReadFile(resolved)
	if err != nil {
		return ModuleDesc{}, fmt.Errorf("import: %w", err)
	}

	parsed, err := parent.ParseFunc(string(data))
	if err != nil {
		return ModuleDesc{}, fmt.Errorf("import: parse %s: %w", resolved, err)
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
		return ModuleDesc{}, fmt.Errorf("import: %s: %w", resolved, err)
	}
	desc.Ref = path
	desc.Kind = "file"
	desc.File = resolved
	desc.Folder = modDir
	// NUR045: stamp the per-export policy identity as soon as the
	// module's addressable id is known (see StampModuleCallGates) — the
	// key its import was checked under, so one profile entry names the
	// module for both.
	StampModuleCallGates(desc.Exports, key)

	// If the module's boru.json declares resources, load them as a
	// "resource" export so they are available as Module.resource.key.
	if err := loadModuleResources(parent, modDir, &desc); err != nil {
		return ModuleDesc{}, fmt.Errorf("import: %s: %w", resolved, err)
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

// checkFileModuleImport applies to a FILE module the three policy checks
// modules.Resolve applies to a native one (NUR079): the modules scope must be
// installed, the `import` op allowed for this module, and the module's own
// subscope not `install: false`. The key is the ref the module is loaded
// under, in clean form (fileModuleKey) — the same one its per-export gates
// carry (StampModuleCallGates), so `modules.scopes."./lib.boru"` names one
// module for both. The check also carries `kind: "file"`, so a profile can
// admit source modules as a class (a module body runs under the importer's
// policy — newModuleBody — so admitting the import widens nothing the body
// could do). No policy is no gate, as everywhere.
//
// A refusal carries its policy code (PolicyRefusal): nothing has run, so the
// coded error is the whole story, and `do [import …] error [dot code]` can
// tell a refused import from a broken one. The scope-level install:false is
// Check's own first step.
func checkFileModuleImport(r *Registry, ref string) error {
	pol := HostPolicy(r)
	if pol == nil {
		return nil
	}
	args := policy.Args{"module": ref, "kind": "file"}
	if err := pol.Check("modules", "import", args); err != nil {
		return PolicyRefusal(r, "import", err)
	}
	if !pol.Scope("modules").Scopes[ref].Installed() {
		return PolicyRefusal(r, "import", &policy.Denied{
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
func loadModuleResources(r *Registry, modDir string, desc *ModuleDesc) error {
	data, err := EffectiveFileOps(r).ReadFile(filepath.Join(modDir, ".boru", "boru.json"))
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

	resources := NewOrderedMap()
	for key, v := range resMap {
		filename, ok := v.(string)
		if !ok {
			return fmt.Errorf("resource %q: value must be a string filename", key)
		}
		format := formatFromExt(r, filename)
		if format == "" {
			return fmt.Errorf("resource %q: unsupported file format %q", key, filename)
		}
		filePath := filepath.Join(modDir, filename)
		vals, err := doRead(r, filePath, "utf8", format, "lf", nil, SrcPos{})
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

// ResolveAnyModule resolves a module reference to its descriptor WITHOUT
// installing its exports, mirroring import's native / bare / file dispatch. It
// lets tooling — notably `boru describe` — load and introspect a module that is
// not one of the resolver's compiled-in builtins ("attempt to load a module if
// unknown"). For a "boru:" reference the registry must have a module Resolver
// installed (modules.InstallResolver). Data-file references are rejected: they
// have no exports to describe.
func ResolveAnyModule(r *Registry, ref string) (ModuleDesc, error) {
	if strings.HasPrefix(ref, "boru:") {
		name := strings.TrimPrefix(ref, "boru:")
		if name == "" {
			return ModuleDesc{}, fmt.Errorf("empty native module name in %q", ref)
		}
		if r.Modules.Resolver == nil {
			return ModuleDesc{}, fmt.Errorf("native module resolver not configured (cannot resolve %q)", ref)
		}
		return r.Modules.Resolver(name, r)
	}
	if isDataFile(r, ref) {
		return ModuleDesc{}, fmt.Errorf("%q is a data file, not a module", ref)
	}
	if !isFilePath(ref) {
		resolved, err := resolveBareModule(r, ref)
		if err != nil {
			return ModuleDesc{}, err
		}
		return loadFileModule(r, resolved)
	}
	return loadFileModule(r, ref)
}
