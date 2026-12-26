// tiergate_test.go holds the lower tiers' linking
// (design/CLI-BASE-LAYER.0.md §3.4, §3.6): a host built on the kernel, the
// parser, basic's words, the pure words and the formats links no network
// code, so its binary is statically linked even with cgo on. A tool built
// on them is one file to copy, with no C library to match on the machine
// it is copied to. It is part 4 of the purity gate (§3.3; `make
// purity-gate`).
//
// Each tier is a small program under testdata (a directory the go tool's
// `./...` leaves alone): tier0 is the kernel and the parser, tier1 adds
// basic's words, tier2 adds the pure words and two of pure's native
// modules, tier3 adds the format family (pure/format/go) — the formats
// through two words of the host's own, the boru:emitlang, boru:parselang
// and boru:parse modules, and boru:string-util with the family's Unicode
// normaliser — and the query family (pure/query/go), boru:minilang with
// nothing from its host. withpraxis adds to tier2 the parts of praxis that
// need no more than the kernel and pure: the print set
// (praxis/go/output), __folder and __file (praxis/go/fileinfo) and the
// boru:rand module (praxis/go/modules/rand). None of them is pure, so tier
// 2 leaves them out (§3.3), and a host that wants its scripts to print or
// to draw random values offers those and links nothing else of praxis.
// withcontent adds basic's content types
// to tier1, whose structured scalars validate what they hold with net,
// net/mail and net/url. withcontent is the gate's negative half: it shows
// the gate sees the network code it is there to keep out.
//
// The tier examples (examples/go, the code of the guide "Building a CLI
// on boru") are held as the gate's own programs are: tiers 0 to 3 must
// reach no network code and build static, and each runs a program. A
// builder starts from them, so what they link is what a builder's CLI
// links. The size check is the gate's own programs': the tier-2 example
// offers every one of pure's modules, and whether §3.8's bound holds
// such a host is open.
//
// Four checks on what the tiers link: the first on every platform, the
// second where the binary is ELF, the third over praxis's leaves and the
// fourth over the whole of praxis.
//
//   - `go list -deps` with cgo on must not reach net or runtime/cgo from a
//     static tier, read for this machine and for linux, darwin and windows
//     targets, since a file built for one platform alone could import net
//     there. It names the import chain when it does, so a failure says
//     which package brought the network code in. withcontent must reach
//     net on each; whether net brings runtime/cgo is the platform's (it
//     does on Linux and the BSDs, not on macOS or Windows).
//   - On Linux the tier is built with cgo on and its binary must have no
//     program interpreter (PT_INTERP) and need no shared library
//     (DT_NEEDED). It runs a program, too, to show the static binary
//     works, and holds tier2 to within 3 MB of tier1 (§3.8).
//   - Each of praxis's leaves — the packages a host takes without
//     praxis's root (praxis/go/CLAUDE.md, "A light set lives in a leaf")
//     — must reach neither the root nor its capability slots, read for
//     the same platforms. withpraxis holds the leaves it offers static as
//     well. boru:time-util (praxis/go/modules/timeutil) and boru:log
//     (praxis/go/modules/log) are held by this check alone: their
//     temporal types are basic's content package's, so a host that offers
//     either links net, and neither is for the static tiers until those
//     types leave content.
//   - No package of praxis may reach modernc.org/sqlite, the driver of
//     the table store, or github.com/voxgig/udk/go, the SDK library the
//     API words are built on, read for the same platforms: the store and
//     the API words are modules of their own (praxis/sqlite/go,
//     praxis/sdk/go), and a host that does not offer one links none of
//     its library (§3.6). Each module must reach its library, so the gate
//     is seen to look for it. The check reads the sources of the packages
//     it reads the imports of, since go test's cache sees the files a test
//     reads and not what `go list` reads.
//
// A fifth check holds the engine those examples are built on, host/go, to
// the kernel (§3.2, rule 3): its go.mod requires boru's own modules and,
// of the rest, only what the kernel's modules require; and each of its
// packages — the engine, and the loop a REPL is built on (host/go/repl)
// — links the kernel and nothing else of boru. Every CLI built on it
// requires and links what it does.
//
// And a sixth holds the examples to the engine: every tier, 0 to 5, is
// built on host, and takes from the kernel its values and types and
// nothing else — no registry, no word struct, no step loop, no parser
// (§4.1).
//
// A seventh holds the terminal module, host/term/go, to the one library
// it is a module for (§3.2, rule 3): its go.mod requires boru's own
// modules, what the kernel's require, the line editor
// (github.com/chzyer/readline) and what the editor requires; and its
// package links the engine's module, the kernel's and the editor, and
// nothing else. The editor imports net, so the terminal is no part of a
// static tier: the first check keeps it out of tiers 0 to 3, and
// examples/go/terminal is where a REPL has it.
//
// If it fails on a package you changed: the static tiers must not import
// net, or a package that does. A word that needs the network belongs in
// a set a host asks for (praxis, design/CLI-BASE-LAYER.0.md §3.6), and a
// type that validates with it belongs in basic's content package. No
// package of praxis may import the SQLite driver, or a package that does:
// code that needs the store belongs in praxis/sqlite/go. praxis reaches
// a store only through its root's slot, praxis.CapSQLite, which boru:io
// reads through an interface of one method that links no SQLite. Nor may
// one import udk: code that makes or drives an SDK belongs in
// praxis/sdk/go, which adds its words to boru:net through the HostWords
// boru:net takes from its host.
package tiergate

import (
	"bufio"
	"bytes"
	"debug/elf"
	"encoding/json"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	term "github.com/boru-lang/boru/host/term/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/fileinfo"
	logmod "github.com/boru-lang/boru/praxis/go/modules/log"
	"github.com/boru-lang/boru/praxis/go/modules/rand"
	"github.com/boru-lang/boru/praxis/go/modules/timeutil"
	"github.com/boru-lang/boru/praxis/go/output"
	format "github.com/boru-lang/boru/pure/format/go"
	"github.com/boru-lang/boru/pure/format/go/grammar"
	fmtmods "github.com/boru-lang/boru/pure/format/go/modules"
	"github.com/boru-lang/boru/pure/format/go/normalize"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
	querymods "github.com/boru-lang/boru/pure/query/go/modules"
)

// The packages the tier programs import, linked into this test binary
// though it never calls them. go test caches a pass by the test binary,
// its flags, and the files and environment the test read; the builds the
// gate runs are not among them. Linking the packages makes a change to any
// of them a new binary, so the gate runs again, and tierSource reads the
// programs' own sources for the same reason.
var (
	_ = core.NewRegistry
	_ = parser.Parse
	_ = host.New
	_ = term.New
	_ = basic.Register
	_ = content.Install
	_ = pure.Register
	_ = puremods.All
	_ = format.DefaultFormats
	_ = fmtmods.All
	_ = grammar.Parse
	_ = normalize.Unicode
	_ = querymods.All
	_ = output.InstallPrint
	_ = fileinfo.Install
	_ = rand.Module
	_ = timeutil.Module
	_ = logmod.Module
)

// tier is one program the gate builds.
type tier struct {
	name    string // the program's name in the gate's report
	dir     string // its directory, as the go tool takes it
	static  bool   // whether its binary must be statically linked
	program string // a program it runs
	want    string // what that program prints
}

// own is one of the gate's own programs, under testdata. It prints the
// values a program leaves as Go values, so a String as its text.
func own(name string, static bool, program string) tier {
	return tier{name, "./testdata/" + name, static, program, "hello, world"}
}

// example is one of the tier examples, which are static. It prints the
// values a program leaves as boru writes them, so a String quoted.
func example(name, program string) tier {
	return tier{"example-" + name, "../../../examples/go/" + name, true, program, "'hello, world'"}
}

var tiers = []tier{
	own("tier0", true, `greet "world"`),
	own("tier1", true, `if true [greet "world"] ["no"]`),
	own("tier2", true, `import "boru:math-util"  import "boru:logic-util"  def twice (macro [[e] [quote [unquote e add unquote e]]])  unpack [w] {w: "ld"}  import module [export "M" {x: 1}]  if (all [((2 add 3) lt 6) ("b" gt "a") ((sort [3 1 2]) deq [1 2 3]) (false not/v apply) ((make Integer "5") eq 5) (5 is Integer) ((canon [1 2]) eq "[1 2]") ((node (append 3 (flex [1 2]))) deq [1 2 3]) ((xml-text <p>ld</p>) eq w) ((({a:1} set "b" 2) get "b") eq 2) ({a:1} has "a") (({a:1} getr "a") eq 1) (({a:1 b:2} del "a") deq {b:2}) ((fold [add] [1 2 3] 0) eq 6) ((each [mul 2] (iota 3)) deq [0 2 4]) ((reverse (range 1 4)) deq [3 2 1]) ((keys {a:1 b:2}) deq ["a" "b"]) ((size [1 2 3]) eq 3) ((flatten [[1] [2 3]]) deq [1 2 3]) ((join "-" ["a" "b"]) eq "a-b") ((filter [0 gt] [1 -2 3]) deq [1 3]) ((push 3 [1 2]) deq [1 2 3]) ((walk {} [1 2] [drop]) deq [1 2]) ((quote x) eq x/q) (istype Integer) ((twice 3) eq 6) ((gensym) is Atom) (M.x eq 1) ((MathUtil.sqrt 16.0) eq 4.0) (LogicUtil.nand true false)]) [greet (convert String (convert Bytes ("wor" add w)))] ["no"]`),
	own("tier3", true, `import "boru:emitlang"  import "boru:string-util"  import "boru:minilang"  import "boru:parselang"  import "boru:parse"  def g Parse.grammar  def seven fn [[nd:Any] [Any] [7]]  Parse.action g '@op:o:INC' seven/v  Parse.abnf g 'op = "inc" / "dec"' {start:'op'}  def op (Parse.parser g)  if (all [((parse json '{"a":[1,2]}') deq {a: [1 2]}) ((parse op 'inc') eq 7) (((decode "toml" "x = 1") get "x") eq 1) (((decode "yaml" "b: c") get "b") eq "c") ((encode "json" {a: [1 2]}) eq '{"a":[1,2]}') ((emit json [1 2]) eq "[1,2]") ((StringUtil.normalize "e\u0301") eq "\u00e9") (('a1b22c333' mini re '[0-9]+').lst.m eq '333') (('report.txt' +gex/*.txt/) eq 'report.txt') ((mini math 'x * 2 + 1' {x:20}) eq 41) (([1 2 3] mini jq 'map(. * 10)') deq [[10 20 30]])]) [greet "world"] ["no"]`),
	own("withpraxis", true, `import "boru:rand"  def r (Rand.with-seed 42)  if (all [((__file) eq "") ((r.int 0 100) eq 75) ((Rand.int 0 10) lt 10)]) [print (greet "world")] ["no"]`),
	own("withcontent", false, `if true [greet "world"] ["no"]`),
	example("tier0", `greet "world"`),
	example("tier1", `if true [greet "world"] ["no"]`),
	example("tier2", `import "boru:math-util"  if ((MathUtil.sqrt 16.0) eq 4.0) [greet "world"] ["no"]`),
	example("tier3", `import "boru:parselang"  import "boru:minilang"  if (all [((parse json '{"a":[1,2]}') deq {a: [1 2]}) (([1 2 3] mini jq 'map(. * 10)') deq [[10 20 30]])]) [greet "world"] ["no"]`),
}

// tier2Room is how much larger than tier1 the tier-2 binary may be
// (design/CLI-BASE-LAYER.0.md §3.8): 3 MB.
const tier2Room = 3 << 20

// netPackages are what makes a binary dynamically linked when cgo is on:
// net's resolver is built with cgo then (on Linux and the BSDs), and
// runtime/cgo brings in the C library and the program interpreter.
var netPackages = []string{"net", "runtime/cgo"}

// platforms are the targets whose import graphs the gate reads: this
// machine's (""), and one of each family the tiers are built for.
var platforms = []string{"", "linux/amd64", "darwin/arm64", "windows/amd64"}

// goTool runs the go tool with cgo on, in this package's directory, for
// platform ("goos/goarch", or "" for this machine's), and returns its
// standard output.
func goTool(t *testing.T, platform string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	if goos, goarch, ok := strings.Cut(platform, "/"); ok {
		cmd.Env = append(cmd.Env, "GOOS="+goos, "GOARCH="+goarch)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return out
}

// importGraph reads the import graph of the program tr, as
// `go list -deps` reports it for platform with cgo on: each package's
// import path, and the paths it imports. A package that uses cgo imports
// the pseudo-package "C", which the go tool links as runtime/cgo, and the
// graph says so. It also returns the program's own import path.
func importGraph(t *testing.T, tr tier, platform string) (map[string][]string, string) {
	t.Helper()
	return packageGraph(t, tr.dir, platform)
}

// packageGraph is importGraph for the package pkg, named as the go tool
// takes it: an import path, or a directory.
func packageGraph(t *testing.T, pkg, platform string) (map[string][]string, string) {
	t.Helper()
	out := goTool(t, platform, "list", "-deps", "-f", "{{.ImportPath}}:{{range .Imports}} {{.}}{{end}}", pkg)
	graph := map[string][]string{}
	var last string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		path, imports, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			t.Fatalf("go list: unexpected line %q", sc.Text())
		}
		deps := strings.Fields(imports)
		for i, d := range deps {
			if d == "C" {
				deps[i] = "runtime/cgo"
			}
		}
		graph[path] = deps
		last = path // -deps lists a package after everything it imports
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("go list: %v", err)
	}
	if last == "" {
		t.Fatalf("go list: no packages for %s", pkg)
	}
	return graph, last
}

// tierSource reads the source of the program tr, so that go test's
// cache, which tracks the files a test reads, sees a change to it.
func tierSource(t *testing.T, tr tier) {
	t.Helper()
	if _, err := os.ReadFile(filepath.Join(tr.dir, "main.go")); err != nil {
		t.Fatalf("read the %s program: %v", tr.name, err)
	}
}

// importChain is the shortest chain of imports from root to target in
// graph, or nil when root does not reach target.
func importChain(graph map[string][]string, root, target string) []string {
	from := map[string]string{root: ""}
	queue := []string{root}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if p == target {
			var chain []string
			for ; p != ""; p = from[p] {
				chain = append([]string{p}, chain...)
			}
			return chain
		}
		for _, q := range graph[p] {
			if _, seen := from[q]; !seen {
				from[q] = p
				queue = append(queue, q)
			}
		}
	}
	return nil
}

func TestTierImportsNoNetwork(t *testing.T) {
	for _, platform := range platforms {
		name, tag := platform, strings.ReplaceAll(platform, "/", "_")
		if platform == "" {
			name, tag = "this machine", "host"
		}
		for _, tr := range tiers {
			t.Run(tr.name+"_"+tag, func(t *testing.T) {
				tierSource(t, tr)
				graph, root := importGraph(t, tr, platform)
				if !tr.static {
					if importChain(graph, root, "net") == nil {
						t.Errorf("%s does not reach net for %s; the gate no longer sees the network code it keeps out of the static tiers", tr.name, name)
					}
					return
				}
				for _, pkg := range netPackages {
					if chain := importChain(graph, root, pkg); chain != nil {
						t.Errorf("%s reaches %s for %s: %s", tr.name, pkg, name, strings.Join(chain, " → "))
					}
				}
			})
		}
	}
}

// praxisRoot is praxis's root package. It links its capability slots
// (praxisRoot/capabilities), and with them net, net/http and crypto/tls.
const praxisRoot = "github.com/boru-lang/boru/praxis/go"

// praxisLeaves are praxis's packages that a host takes without its root,
// relative to it. bodymod, the scaffold of a module written in boru,
// boru:sift, whose body imports only pure modules, and boru:test, whose
// body imports none, are among them: a host of tier 2 or 3 lends the
// language and takes any of them without praxis's effects. (boru:cli and
// boru:vault-tui import no root package either, but their bodies import
// boru:io, boru:tui and boru:vault, which do.)
var praxisLeaves = []string{"output", "fileinfo", "modules/rand", "modules/timeutil", "modules/log", "bodymod", "modules/sift", "modules/test"}

func TestPraxisLeavesImportNoRoot(t *testing.T) {
	for _, platform := range platforms {
		name, tag := platform, strings.ReplaceAll(platform, "/", "_")
		if platform == "" {
			name, tag = "this machine", "host"
		}
		for _, leaf := range praxisLeaves {
			t.Run(strings.ReplaceAll(leaf, "/", "_")+"_"+tag, func(t *testing.T) {
				graph, root := packageGraph(t, praxisRoot+"/"+leaf, platform)
				for _, pkg := range []string{praxisRoot, praxisRoot + "/capabilities"} {
					if chain := importChain(graph, root, pkg); chain != nil {
						t.Errorf("%s reaches %s for %s: %s", leaf, pkg, name, strings.Join(chain, " → "))
					}
				}
			})
		}
	}
}

// sqliteDriver is the SQLite driver the table store is built on, which
// brings eight modules more (design/CLI-BASE-LAYER.0.md §2.3), and
// praxisSQLite the module that holds the store. A host that offers
// praxis without praxisSQLite links none of the driver.
const (
	sqliteDriver = "modernc.org/sqlite"
	praxisSQLite = "github.com/boru-lang/boru/praxis/sqlite/go"
)

func TestPraxisLinksNoSQLite(t *testing.T) { praxisLinksNo(t, sqliteDriver, praxisSQLite) }

// udkSDK is the SDK library the API words make their SDKs with, which
// brings voxgig/struct, and praxisSDK the module that holds the words. A
// host that offers praxis without praxisSDK links neither.
const (
	udkSDK    = "github.com/voxgig/udk/go"
	praxisSDK = "github.com/boru-lang/boru/praxis/sdk/go"
)

func TestPraxisLinksNoUDK(t *testing.T) { praxisLinksNo(t, udkSDK, praxisSDK) }

// praxisLinksNo holds lib, the library one of praxis's family modules is
// built on, out of every package of praxis, for each platform, and checks
// that module, which is to reach it, still does: a gate that no longer
// saw the library would pass whatever praxis linked.
func praxisLinksNo(t *testing.T, lib, module string) {
	t.Helper()
	for _, platform := range platforms {
		name, tag := platform, strings.ReplaceAll(platform, "/", "_")
		if platform == "" {
			name, tag = "this machine", "host"
		}
		t.Run(tag, func(t *testing.T) {
			readBoruSources(t, praxisRoot+"/...", platform)
			graph, _ := packageGraph(t, praxisRoot+"/...", platform)
			var seen int
			for pkg := range graph {
				if pkg != praxisRoot && !strings.HasPrefix(pkg, praxisRoot+"/") {
					continue
				}
				seen++
				if chain := importChain(graph, pkg, lib); chain != nil {
					t.Errorf("%s reaches %s for %s: %s", pkg, lib, name, strings.Join(chain, " → "))
				}
			}
			if seen == 0 {
				t.Fatalf("go list found no package of %s for %s", praxisRoot, name)
			}
			readBoruSources(t, module, platform)
			graph, root := packageGraph(t, module, platform)
			if importChain(graph, root, lib) == nil {
				t.Errorf("%s does not reach %s for %s; the gate no longer sees the library it keeps out of praxis", module, lib, name)
			}
		})
	}
}

// readBoruSources reads the Go files of every package of this repository
// that pattern reaches for platform. The gate reads their imports through
// `go list`, which go test's cache does not see; reading the files does,
// so a change to one runs the gate again.
func readBoruSources(t *testing.T, pattern, platform string) {
	t.Helper()
	out := goTool(t, platform, "list", "-deps", "-f", "{{.ImportPath}}\t{{.Dir}}", pattern)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		path, dir, ok := strings.Cut(line, "\t")
		if !ok || !strings.HasPrefix(path, "github.com/boru-lang/boru/") {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read the sources of %s: %v", path, err)
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".go") {
				if _, err := os.ReadFile(filepath.Join(dir, e.Name())); err != nil {
					t.Fatalf("read %s: %v", filepath.Join(dir, e.Name()), err)
				}
			}
		}
	}
}

// boruPrefix is the import-path prefix of the repository's modules, and
// hostModule the engine a Go program embeds boru with: the tier examples
// are built on it, as a builder's CLI is.
const (
	boruPrefix = "github.com/boru-lang/boru/"
	hostModule = boruPrefix + "host/go"
)

// kernelModules are the kernel's modules, as directories of the
// repository: the interpreter, the parser and the static check.
var kernelModules = []string{"core/go", "parser/go", "check/go"}

// requirements reads the go.mod in dir, a module's directory in the
// repository, and returns the path of every module it requires, directly
// or indirectly. It reads the file itself too, so that go test's cache,
// which tracks the files a test reads, sees a change to it.
func requirements(t *testing.T, dir string) []string {
	t.Helper()
	path := filepath.Join("..", "..", "..", filepath.FromSlash(dir), "go.mod")
	if _, err := os.ReadFile(path); err != nil {
		t.Fatalf("read %s's go.mod: %v", dir, err)
	}
	var mod struct{ Require []struct{ Path string } }
	if err := json.Unmarshal(goTool(t, "", "mod", "edit", "-json", path), &mod); err != nil {
		t.Fatalf("go mod edit -json %s: %v", path, err)
	}
	var paths []string
	for _, r := range mod.Require {
		paths = append(paths, r.Path)
	}
	return paths
}

// TestHostCarriesTheKernelAlone holds host/go to the kernel
// (design/CLI-BASE-LAYER.0.md §3.2, rule 3). Its go.mod requires boru's
// own modules and, of the rest, only what the kernel's modules require: a
// builder who takes the engine takes no library the kernel does not have.
// And every package of the module links the kernel's modules and their
// libraries and nothing else: basic and pure, which its go.mod names, are
// its tests' alone, so a host chooses every word, format and effect itself
// (§3.7). The packages are the ones the go tool finds in the module, so
// one added later is held as the engine is.
func TestHostCarriesTheKernelAlone(t *testing.T) {
	// What the package may link: itself, the kernel's modules, and what
	// those require.
	kernel := map[string]bool{hostModule: true}
	for _, dir := range kernelModules {
		kernel[boruPrefix+dir] = true
		for _, req := range requirements(t, dir) {
			kernel[req] = true
		}
	}

	required := requirements(t, "host/go")
	if len(required) == 0 {
		t.Fatal("host/go's go.mod requires nothing; the gate would pass by reading nothing")
	}
	for _, req := range required {
		if !strings.HasPrefix(req, boruPrefix) && !kernel[req] {
			t.Errorf("host/go's go.mod requires %s, which the kernel (%s) does not: the engine carries no third-party module beyond the kernel's", req, strings.Join(kernelModules, ", "))
		}
	}

	for _, platform := range platforms {
		name, tag := platform, strings.ReplaceAll(platform, "/", "_")
		if platform == "" {
			name, tag = "this machine", "host"
		}
		t.Run(tag, func(t *testing.T) {
			readBoruSources(t, hostModule+"/...", platform)
			packages := strings.Fields(string(goTool(t, platform, "list", hostModule+"/...")))
			for _, want := range []string{hostModule, hostModule + "/repl"} {
				if !slices.Contains(packages, want) {
					t.Fatalf("go list found no package %s for %s; the gate no longer sees what the module holds", want, name)
				}
			}
			for _, root := range packages {
				linked := linkedModules(t, root, platform, name, kernel)
				// The gate is seen to look: the engine is built on each of
				// the kernel's modules, and a list that named none of them
				// would pass whatever the package linked.
				for _, dir := range kernelModules {
					if !linked[boruPrefix+dir] {
						t.Errorf("%s does not link %s for %s; the gate no longer sees what the package links", root, dir, name)
					}
				}
			}
		})
	}
}

// linkedModules lists the modules whose packages root links for platform
// (name, as a report calls it), the standard library's left out. It
// reports each that is not one root may link, with the chain of imports
// that brought it in.
func linkedModules(t *testing.T, root, platform, name string, may map[string]bool) map[string]bool {
	t.Helper()
	graph, _ := packageGraph(t, root, platform)
	out := goTool(t, platform, "list", "-deps", "-f", "{{.ImportPath}}\t{{if .Module}}{{.Module.Path}}{{end}}", root)
	linked := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pkg, module, _ := strings.Cut(line, "\t")
		if module == "" {
			continue // the standard library's
		}
		linked[module] = true
		if !may[module] {
			t.Errorf("%s links %s, of %s, for %s: %s", root, pkg, module, name, strings.Join(importChain(graph, root, pkg), " → "))
		}
	}
	return linked
}

// TestTermCarriesTheEditorAlone holds the terminal module, host/term/go,
// to the one library it is a module for (design/CLI-BASE-LAYER.0.md §3.2,
// rule 3). The engine's module is held from the line editor above; this
// is the other side. The terminal's go.mod requires boru's own modules,
// what the kernel's modules require, the editor
// (github.com/chzyer/readline) and what the editor's own go.mod requires,
// golang.org/x/sys. Its package links the engine's module, the kernel's
// and their libraries, and the editor, and nothing else: basic and pure,
// which its go.mod names, are its tests' alone, so a host that takes the
// terminal takes no word, format or effect with it. The package is seen
// to link the engine and the editor, so that a list which named neither
// does not pass.
func TestTermCarriesTheEditorAlone(t *testing.T) {
	const (
		termModule  = boruPrefix + "host/term/go"
		editor      = "github.com/chzyer/readline"
		editorNeeds = "golang.org/x/sys"
	)
	may := map[string]bool{termModule: true, hostModule: true, editor: true}
	for _, dir := range kernelModules {
		may[boruPrefix+dir] = true
		for _, req := range requirements(t, dir) {
			may[req] = true
		}
	}

	required := requirements(t, "host/term/go")
	if !slices.Contains(required, editor) {
		t.Fatalf("host/term/go's go.mod does not require %s; the gate no longer sees what the module is built on", editor)
	}
	for _, req := range required {
		if !strings.HasPrefix(req, boruPrefix) && !may[req] && req != editorNeeds {
			t.Errorf("host/term/go's go.mod requires %s: the terminal carries the line editor (%s) and no other third-party module beyond the kernel's", req, editor)
		}
	}

	for _, platform := range platforms {
		name, tag := platform, strings.ReplaceAll(platform, "/", "_")
		if platform == "" {
			name, tag = "this machine", "host"
		}
		t.Run(tag, func(t *testing.T) {
			readBoruSources(t, termModule, platform)
			linked := linkedModules(t, termModule, platform, name, may)
			for _, want := range []string{hostModule, editor} {
				if !linked[want] {
					t.Errorf("%s does not link %s for %s; the gate no longer sees what the package links", termModule, want, name)
				}
			}
		})
	}
}

// kernelTypeName matches the name of a type the kernel declares: TString,
// TMap.
var kernelTypeName = regexp.MustCompile(`^T[A-Z][A-Za-z0-9]*$`)

// kernelValueNames reads the kernel's source for the names an example
// built on the engine may take from it: the type Value; a type (a
// package-level variable named as kernelTypeName has it); and a function
// that makes a value — one of its results is a Value or a []Value — or
// reads one — its first parameter is a Value — and takes neither a
// registry nor an engine. What else the kernel exports is the engine's to
// use: the registry, a word's struct, the tape, the step loop.
func kernelValueNames(t *testing.T) map[string]bool {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "core", "go")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	names := map[string]bool{"Value": true}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := goparser.ParseFile(fset, filepath.Join(dir, name), nil, goparser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				for _, spec := range d.Specs {
					for _, id := range spec.(*ast.ValueSpec).Names {
						if kernelTypeName.MatchString(id.Name) {
							names[id.Name] = true
						}
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.IsExported() && isOverValues(d.Type) {
					names[d.Name.Name] = true
				}
			}
		}
	}
	return names
}

// isOverValues reports whether a function of the kernel makes a value or
// reads one, and takes neither a registry nor an engine.
func isOverValues(fn *ast.FuncType) bool {
	params, results := fieldTypes(fn.Params), fieldTypes(fn.Results)
	if slices.Contains(params, "*Registry") || slices.Contains(params, "*Engine") {
		return false
	}
	makes := slices.Contains(results, "Value") || slices.Contains(results, "[]Value")
	reads := len(params) > 0 && params[0] == "Value"
	return makes || reads
}

// fieldTypes gives the type of each field of a parameter or result list,
// as it is written.
func fieldTypes(list *ast.FieldList) []string {
	var out []string
	if list == nil {
		return out
	}
	for _, field := range list.List {
		out = append(out, types.ExprString(field.Type))
	}
	return out
}

// TestTierExamplesAreBuiltOnHost holds the examples of every tier to the
// engine (design/CLI-BASE-LAYER.0.md §4.1): each imports host, does not
// import the parser, and names nothing of the kernel but values and types
// (kernelValueNames). They are the code of the guide a builder copies
// from, and the ritual they once spelled out — a registry built by hand, a
// word as a struct of a struct, the parse and the step loop — is the
// engine's now. Tier 5 is the whole language as the engine takes it
// (lang.Sets, lang.Grant, lang.Modules), so a builder who starts at tier 0
// and ends at tier 5 changes a list of sets and no call.
func TestTierExamplesAreBuiltOnHost(t *testing.T) {
	const parserModule = boruPrefix + "parser/go"
	const coreModule = boruPrefix + "core/go"
	allowed := kernelValueNames(t)
	// The reading of the kernel is itself held: were it to allow the
	// ritual, or to lose the values, this gate would hold nothing.
	for _, name := range []string{"Value", "TString", "TMap", "NewString", "AsString", "NewList", "FromNative", "ToNative"} {
		if !allowed[name] {
			t.Errorf("the kernel's values and types do not include core.%s", name)
		}
	}
	for _, name := range []string{"NewRegistry", "NewTop", "NewTape", "NativeFunc", "FuncSig", "Registry", "InstallDef", "DiagText", "TCOState"} {
		if allowed[name] {
			t.Errorf("the kernel's values and types include core.%s", name)
		}
	}
	for _, name := range []string{"tier0", "tier1", "tier2", "tier3", "tier4", "tier5"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("..", "..", "..", "examples", "go", name, "main.go")
			file, err := goparser.ParseFile(token.NewFileSet(), path, nil, goparser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			kernel, onHost := "", false
			for _, imp := range file.Imports {
				switch target, _ := strconv.Unquote(imp.Path.Value); target {
				case hostModule:
					onHost = true
				case parserModule:
					t.Errorf("%s imports the parser; the engine parses a program (host.Engine.Eval)", name)
				case coreModule:
					kernel = "core"
					if imp.Name != nil {
						kernel = imp.Name.Name
					}
				}
			}
			if !onHost {
				t.Errorf("%s does not import %s; the tier examples are built on the engine", name, hostModule)
			}
			ast.Inspect(file, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == kernel && !allowed[sel.Sel.Name] {
					t.Errorf("%s names core.%s; an example built on the engine takes the kernel's values and types and nothing else", name, sel.Sel.Name)
				}
				return true
			})
		})
	}
}

func TestTierBinaryIsStatic(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("the binary's linking is read from its ELF headers; %s binaries are not ELF, or link the system's C library by design", runtime.GOOS)
	}
	env := strings.Fields(string(goTool(t, "", "env", "CC", "GOARCH", "GOHOSTARCH")))
	if len(env) != 3 {
		t.Fatalf("go env CC GOARCH GOHOSTARCH: got %q", env)
	}
	cc, goarch, hostarch := env[0], env[1], env[2]
	sizes := map[string]int64{}
	for _, tr := range tiers {
		t.Run(tr.name, func(t *testing.T) {
			if !tr.static {
				// The negative half builds with cgo, so it needs a C
				// toolchain for the target; the static tiers need none.
				if _, err := exec.LookPath(cc); err != nil {
					t.Skipf("%s links cgo, and the C compiler %q is not installed: %v", tr.name, cc, err)
				}
				if goarch != hostarch {
					t.Skipf("%s links cgo, and a cgo build for %s on %s needs that architecture's C library", tr.name, goarch, hostarch)
				}
			}
			tierSource(t, tr)
			bin := filepath.Join(t.TempDir(), tr.name)
			goTool(t, "", "build", "-o", bin, tr.dir)
			if fi, err := os.Stat(bin); err == nil {
				sizes[tr.name] = fi.Size()
			}
			interp, needed := dynamicLinking(t, bin)
			switch {
			case tr.static && (interp != "" || len(needed) > 0):
				t.Errorf("%s is dynamically linked with cgo on: interpreter %q, needs %v", tr.name, interp, needed)
			case !tr.static && interp == "" && len(needed) == 0:
				t.Errorf("%s is statically linked with cgo on; the gate no longer sees the dynamic linking it keeps out of the static tiers", tr.name)
			}

			out, err := exec.Command(bin, tr.program).CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s", tr.name, err, out)
			}
			if got, want := strings.TrimSpace(string(out)), tr.want; got != want {
				t.Errorf("%s answers %q, want %q", tr.name, got, want)
			}
		})
	}
	if t1, t2 := sizes["tier1"], sizes["tier2"]; t1 == 0 || t2 == 0 {
		t.Errorf("tier1 is %d bytes and tier2 %d: both must build for the gate to compare them", t1, t2)
	} else if t2-t1 > tier2Room {
		t.Errorf("tier2 is %d bytes, %d more than tier1's %d; a tier-2 host is within %d of tier 1 (design/CLI-BASE-LAYER.0.md §3.8)", t2, t2-t1, t1, tier2Room)
	}
}

// dynamicLinking reads the ELF binary at path: its program interpreter
// (PT_INTERP), empty when it has none, and the shared libraries it needs
// (DT_NEEDED).
func dynamicLinking(t *testing.T, path string) (string, []string) {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	defer f.Close()
	var interp string
	for _, p := range f.Progs {
		if p.Type != elf.PT_INTERP {
			continue
		}
		b := make([]byte, p.Filesz)
		if _, err := p.ReadAt(b, 0); err != nil {
			t.Fatalf("read %s's interpreter: %v", path, err)
		}
		interp = strings.TrimRight(string(b), "\x00")
		if interp == "" {
			interp = "(unnamed)"
		}
	}
	needed, err := f.ImportedLibraries()
	if err != nil {
		t.Fatalf("read %s's libraries: %v", path, err)
	}
	return interp, needed
}
