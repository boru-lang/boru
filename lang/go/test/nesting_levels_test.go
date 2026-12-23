package test

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/loader"
)

// The levels the language layer bounds for itself, on what the kernel's
// count carries for it (core's nesting_levels.go):
//
//   - a file IMPORT in progress. A file met again while its own import is
//     still running is refused where the cycle closes (import_cycle), and a
//     chain of imports at loader.MaxImportDepth. Two files that imported
//     each other were ten gigabytes and a minute from the count's refusal
//     (NUR537).
//   - a SANDBOX in progress, to the depth the policy allows
//     (limits.maxSubEngineDepth, 8 where none is set). The limit was
//     declared and read nowhere: a program that ran itself in a sandbox was
//     2,366 deep and held 5.9 GB when it was stopped by hand (NUR536).
//
// And the level the count carries on where it did not: a branch `await`
// waits for is nested where the await stands — for as long as it waits.

// levelsHost is a fresh interpreter over files (path → text), which may hold
// `limit` runs at once (0: the default).
func levelsHost(t *testing.T, limit int, files map[string]string) *lang.Boru {
	t.Helper()
	a, err := lang.New()
	if err != nil {
		t.Fatalf("lang.New: %v", err)
	}
	mem := capabilities.NewMem()
	for path, text := range files {
		// The model keys a file by its resolved, OS-native path.
		mem.Files[filepath.Clean(filepath.FromSlash(path))] = []byte(text)
	}
	a.SetFileOps(mem)
	if limit > 0 {
		a.NativeRegistry().SetRunDepthLimit(limit)
	}
	return a
}

// levelsOn runs src on a, and checks that nothing is left in progress on its
// stack afterwards: no run, no import, no sandbox — whether the run ended
// well or was refused.
func levelsOn(t *testing.T, a *lang.Boru, src string) ([]native.Value, error) {
	t.Helper()
	out, err := a.RunInterpValues(src)
	r := a.NativeRegistry()
	if stack, runs := r.EvalNesting(); stack != 0 || runs != 0 {
		t.Fatalf("%.60q: the count holds %d bytes in %d runs after the run", src, stack, runs)
	}
	if left := r.ImportsInProgress(); left != nil {
		t.Fatalf("%.60q: imports still in progress after the run: %v", src, left)
	}
	if depth := r.SandboxDepth(); depth != 0 {
		t.Fatalf("%.60q: %d sandboxes still in progress after the run", src, depth)
	}
	return out, err
}

func levelsRun(t *testing.T, limit int, files map[string]string, src string) ([]native.Value, error) {
	t.Helper()
	return levelsOn(t, levelsHost(t, limit, files), src)
}

// trail is the files of an import cycle or chain as the error names them.
func trail(files ...string) string {
	for i, f := range files {
		files[i] = filepath.Clean(filepath.FromSlash(f))
	}
	return strings.Join(files, " → ")
}

// wantCoded asserts err is, or wraps, the boru error with this code and
// exactly this detail, and returns it.
func wantCoded(t *testing.T, what string, err error, code, detail string) *core.BoruError {
	t.Helper()
	var be *core.BoruError
	if !errors.As(err, &be) {
		t.Fatalf("%s: err = %T %v, want a [%s]", what, err, err, code)
	}
	if be.Code != code || be.Detail != detail {
		t.Fatalf("%s:\n got [%s] %s\nwant [%s] %s", what, be.Code, be.Detail, code, detail)
	}
	return be
}

// wantErrorValue asserts out is one Error value with this code, whose
// message holds every one of the fragments.
func wantErrorValue(t *testing.T, what string, out []native.Value, err error, code string, fragments ...string) {
	t.Helper()
	if err != nil || len(out) != 1 || !core.IsError(out[0]) {
		t.Fatalf("%s: want one Error value, got %s / %v", what, rendered(out), err)
	}
	info, _ := core.AsError(out[0])
	if info.Code != code {
		t.Fatalf("%s: an Error value [%s] %s, want code %s", what, info.Code, info.Message, code)
	}
	for _, f := range fragments {
		if !strings.Contains(info.Message, f) {
			t.Fatalf("%s: the Error value's message lacks %q: %s", what, f, info.Message)
		}
	}
}

// chainFiles is the files m0 … m<depth>, each importing the next and
// exporting its own number as M<i>.a; the last one's first line is `last`.
func chainFiles(depth int, last string) map[string]string {
	files := make(map[string]string, depth+1)
	for i := 0; i <= depth; i++ {
		next := fmt.Sprintf("import \"./m%d.boru\"\n", i+1)
		if i == depth {
			next = last
		}
		files[fmt.Sprintf("m%d.boru", i)] = fmt.Sprintf("%sexport \"M%d\" { a: %d }\n", next, i, i)
	}
	return files
}

func TestImportCycleIsRefusedWhereItCloses(t *testing.T) {
	two := map[string]string{
		"a.boru": "import \"./b.boru\"\nexport \"A\" { a: 1 }\n",
		"b.boru": "import \"./a.boru\"\nexport \"B\" { b: 2 }\n",
	}
	cases := []struct {
		name  string
		files map[string]string
		src   string
		path  string // the import that closes the cycle, as its file writes it
		trail string // the cycle, from the file met again round to itself
		under []string
	}{
		{"a file that imports itself",
			map[string]string{"s.boru": "import \"./s.boru\"\nexport \"S\" { a: 1 }\n"},
			`import "./s.boru" S.a`,
			"./s.boru", trail("s.boru", "s.boru"), []string{"./s.boru"}},
		{"two files that import each other",
			two, `import "./a.boru" A.a`,
			"./a.boru", trail("a.boru", "b.boru", "a.boru"), []string{"./a.boru", "b.boru"}},
		// The cycle is the same one whichever file a program enters it by,
		// and is named from the file that is met again.
		{"the same two, entered by the other",
			two, `import "./b.boru" B.b`,
			"./b.boru", trail("b.boru", "a.boru", "b.boru"), []string{"./b.boru", "a.boru"}},
		{"five files in a ring",
			chainFiles(4, "import \"./m0.boru\"\n"), `import "./m0.boru" M0.a`,
			"./m0.boru", trail("m0.boru", "m1.boru", "m2.boru", "m3.boru", "m4.boru", "m0.boru"),
			[]string{"./m0.boru", "m1.boru", "m2.boru", "m3.boru", "m4.boru"}},
		// The files on the way IN to a cycle are not part of it: the trail
		// starts at the file that is met again, and the files before it are
		// where every error inside an import names them — before the error.
		{"a cycle the first import leads to and is not in",
			map[string]string{
				"p.boru": "import \"./q.boru\"\nexport \"P\" { a: 1 }\n",
				"q.boru": "import \"./r.boru\"\nexport \"Q\" { a: 2 }\n",
				"r.boru": "import \"./q.boru\"\nexport \"R\" { a: 3 }\n",
			}, `import "./p.boru" P.a`,
			"./q.boru", trail("q.boru", "r.boru", "q.boru"), []string{"./p.boru", "q.boru", "r.boru"}},
		// A file is the file its path resolves to, however the path is
		// spelled where it is written.
		{"a file reached again by another spelling",
			map[string]string{"s.boru": "import \"./sub/../s.boru\"\nexport \"S\" { a: 1 }\n"},
			`import "./s.boru" S.a`,
			"./sub/../s.boru", trail("s.boru", "s.boru"), []string{"./s.boru"}},
		{"files in a directory, by paths relative to each",
			map[string]string{
				"lib/a.boru": "import \"./b.boru\"\nexport \"A\" { a: 1 }\n",
				"lib/b.boru": "import \"../lib/a.boru\"\nexport \"B\" { b: 2 }\n",
			}, `import "./lib/a.boru" A.a`,
			"../lib/a.boru", trail("lib/a.boru", "lib/b.boru", "lib/a.boru"), []string{"./lib/a.boru", "lib/b.boru"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			detail := fmt.Sprintf("import: %q is already being imported — %s", c.path, c.trail)

			_, err := levelsRun(t, 0, c.files, c.src)
			be := wantCoded(t, "the run", err, "import_cycle", detail)
			// It is raised by the `import` that closes the cycle, in the
			// file that wrote it, and each import on the way out names its
			// file before it, as it does for any error of a file's body.
			if be.Row != 1 || be.Col != 1 {
				t.Errorf("the refusal is placed at %d:%d, want the import that closes the cycle, 1:1", be.Row, be.Col)
			}
			if !strings.Contains(be.Hint, "cannot import itself") {
				t.Errorf("the refusal's hint does not say what is wrong: %q", be.Hint)
			}
			msg := err.Error()
			for i, file := range c.under {
				// The outermost import names its path as the program wrote
				// it, with no file's directory to resolve it against; an
				// import inside a file names the path it resolved against
				// that file's directory, in the host's spelling.
				if i > 0 {
					file = filepath.FromSlash(file)
				}
				prefix := "import: " + file + ": "
				if !strings.Contains(msg, prefix) {
					t.Errorf("the error lacks %q on its way out: %.200s", prefix, msg)
				}
				msg = msg[strings.Index(msg, prefix)+len(prefix):]
			}

			// It is an ordinary error: `do` traps it, and its code tells it
			// from a file that is missing or does not parse.
			out, err := levelsRun(t, 0, c.files, "do [ "+c.src+" ] error [ dot code ]")
			if err != nil || rendered(out) != "import_cycle" {
				t.Fatalf("the cycle, trapped: %s / %v, want its code", rendered(out), err)
			}
		})
	}
}

func TestImportsThatMeetAFileAgainWithoutACycle(t *testing.T) {
	files := map[string]string{
		"base.boru":  "export \"Base\" { v: 10 }\n",
		"left.boru":  "import \"./base.boru\"\nexport \"Left\" { v: (Base.v add 1) }\n",
		"right.boru": "import \"./base.boru\"\nexport \"Right\" { v: (Base.v add 2) }\n",
		"top.boru":   "import \"./left.boru\"\nimport \"./right.boru\"\nexport \"Top\" { v: (Left.v add Right.v) }\n",
		// A file whose function imports the file itself. The function is
		// called once the file's import is over.
		"lazy.boru": "def again fn [[] [Any] [ import \"./lazy.boru\" Lazy.n ]]\nexport \"Lazy\" { n: 1 again: again/v }\n",
		"s.boru":    "import \"./s.boru\"\nexport \"S\" { a: 1 }\n",
	}
	for _, c := range []struct{ name, src, want string }{
		// What is refused is a file met while its own import is IN
		// PROGRESS. Two imports of one file that are over before the next
		// begins are two loads of it.
		{"a file two others both import", `import "./top.boru" Top.v`, `23`},
		{"a file imported twice in a row", `import "./base.boru" import "./base.boru" Base.v`, `10`},
		{"a function that imports, called twice",
			`def f fn [[] [Any] [ import "./base.boru" Base.v ]] f f`, `10 10`},
		{"a file imported again by its own function, after its import is over",
			`import "./lazy.boru" Lazy.again`, `1`},
	} {
		out, err := levelsRun(t, 0, files, c.src)
		if err != nil || rendered(out) != c.want {
			t.Errorf("%s: %s / %v, want %s", c.name, rendered(out), err, c.want)
		}
	}

	// A refused import leaves nothing in progress: the same interpreter
	// imports a sound file afterwards, and the file that imports itself is
	// refused again with the same cycle — not a longer one.
	a := levelsHost(t, 0, files)
	detail := fmt.Sprintf("import: %q is already being imported — %s", "./s.boru", trail("s.boru", "s.boru"))
	for round := 1; round <= 2; round++ {
		_, err := levelsOn(t, a, `import "./s.boru" S.a`)
		wantCoded(t, fmt.Sprintf("the file that imports itself, round %d", round), err, "import_cycle", detail)
		out, err := levelsOn(t, a, `import "./top.boru" Top.v`)
		if err != nil || rendered(out) != `23` {
			t.Fatalf("a sound import after the refused one, round %d: %s / %v, want 23", round, rendered(out), err)
		}
	}
}

func TestImportChainIsBoundedAtMaxImportDepth(t *testing.T) {
	if testing.Short() {
		t.Skip("three chains of a hundred imports, each a registry of its own")
	}
	max := loader.MaxImportDepth

	// A chain of exactly as many imports as may be in progress is loaded:
	// m0 … m<max-1>, the last importing nothing.
	out, err := levelsRun(t, 0, chainFiles(max-1, ""), `import "./m0.boru" M0.a`)
	if err != nil || rendered(out) != `0` {
		t.Fatalf("a chain of %d imports: %s / %v, want 0", max, rendered(out), err)
	}

	// One more is refused, by the import that would begin it. The files do
	// not form a cycle, so nothing but the bound ends them; and the refusal
	// leaves as the one error, under no file's name — there are a hundred
	// imports on the way out.
	files := chainFiles(max, "")
	_, err = levelsRun(t, 0, files, `import "./m0.boru" M0.a`)
	be, ok := err.(*core.BoruError)
	if !ok {
		t.Fatalf("a chain of %d imports: err = %T %.300v, want the refusal, unwrapped", max+1, err, err)
	}
	wantCoded(t, fmt.Sprintf("a chain of %d imports", max+1), err, "evaluation_limit",
		fmt.Sprintf("import: %q nested %d deep — at most %d imports may be in progress, one inside another: … → %s",
			fmt.Sprintf("./m%d.boru", max), max+1, max,
			trail(fmt.Sprintf("m%d.boru", max-3), fmt.Sprintf("m%d.boru", max-2), fmt.Sprintf("m%d.boru", max-1), fmt.Sprintf("m%d.boru", max))))
	if be.Row != 1 || be.Col != 1 {
		t.Errorf("the refusal is placed at %d:%d, want the import that had no room, 1:1", be.Row, be.Col)
	}
	if !strings.Contains(be.Hint, "no end") {
		t.Errorf("the refusal's hint does not say what to look for: %q", be.Hint)
	}

	// And it is trapped as any error is.
	out, err = levelsRun(t, 0, files, `do [ import "./m0.boru" ] error [ dot code ]`)
	if err != nil || rendered(out) != "evaluation_limit" {
		t.Fatalf("the refused chain, trapped: %s / %v, want its code", rendered(out), err)
	}
}

func TestImportCycleThroughABranch(t *testing.T) {
	files := map[string]string{
		"base.boru": "export \"Base\" { v: 10 }\n",
		// The file's body waits for a branch, and the branch imports…
		"aw.boru": "import \"boru:time-util\"\ndef r (TimeUtil.await [[ import \"./aw.boru\" 1 ]])\nexport \"Aw\" { r: r }\n",
		"ok.boru": "import \"boru:time-util\"\ndef r (TimeUtil.await [[ import \"./base.boru\" Base.v ]])\nexport \"Ok\" { r: r }\n",
	}
	// …the file itself: its import is in progress on the stack that waits
	// for the branch, so the branch is refused it. await answers a failed
	// branch with the Error value, and the file's import ends.
	out, err := levelsRun(t, 0, files, `import "./aw.boru" Aw.r`)
	wantErrorValue(t, "a file imported from a branch of its own body", out, err, "import_cycle",
		fmt.Sprintf("%q is already being imported — %s", "./aw.boru", trail("aw.boru", "aw.boru")))

	// …another file: nothing is met again.
	out, err = levelsRun(t, 0, files, `import "./ok.boru" Ok.r`)
	if err != nil || rendered(out) != `[10]` {
		t.Fatalf("another file imported from a branch: %s / %v, want [10]", rendered(out), err)
	}
}

func TestCheckReportsAnImportCycle(t *testing.T) {
	files := map[string]string{
		"s.boru":    "import \"./s.boru\"\nexport \"S\" { a: 1 }\n",
		"a.boru":    "import \"./b.boru\"\nexport \"A\" { a: 1 }\n",
		"b.boru":    "import \"./a.boru\"\nexport \"B\" { b: 2 }\n",
		"base.boru": "export \"Base\" { v: 10 }\n",
	}
	cycleErrors := func(src string) (errs, others int) {
		t.Helper()
		res, err := levelsHost(t, 0, files).Check(src)
		if err != nil {
			t.Fatalf("Check(%q): %v", src, err)
		}
		for _, d := range res.Diagnostics {
			if d.Code != "import_cycle" {
				continue
			}
			if d.Severity == lang.SeverityError {
				errs++
			} else {
				others++
			}
		}
		return errs, others
	}

	// The check pass loads an import as the run does, so it meets the cycle
	// the run meets, and reports it at the program's import as the error it
	// is — not as a module nothing is known of, whose names then read as
	// undefined.
	for _, src := range []string{`import "./s.boru" 1`, `import "./a.boru" 1`} {
		if errs, _ := cycleErrors(src); errs != 1 {
			t.Errorf("Check(%q): %d import_cycle errors, want 1", src, errs)
		}
	}
	// Under `do` the run raises nothing its program did not trap, and the
	// check reports no error there.
	if errs, _ := cycleErrors(`do [ import "./s.boru" ] error [ dot code ]`); errs != 0 {
		t.Errorf("a trapped cycle is reported as %d errors, want none", errs)
	}
	// A sound import reports none of either kind.
	if errs, others := cycleErrors(`import "./base.boru" Base.v`); errs != 0 || others != 0 {
		t.Errorf("a sound import reports import_cycle: %d errors, %d others", errs, others)
	}
}

// sandboxPolicy is a policy that lets its program do anything a sandbox may
// be given — run words, import modules, boru:vm among them — and declares
// that sandboxes may nest `depth` deep (0: it declares nothing).
func sandboxPolicy(depth int) string {
	limits := ""
	if depth != 0 {
		limits = fmt.Sprintf(" limits: { maxSubEngineDepth: %d }", depth)
	}
	return `{ scopes: { engine: { words: { default: "allow" } } modules: { words: { default: "allow" } } }` + limits + ` }`
}

// sandboxChain is the program that runs `inner` at the bottom of one
// sandbox per depth given, the first outermost, each under sandboxPolicy of
// its depth.
func sandboxChain(inner string, depths ...int) string {
	code := inner
	for i := len(depths) - 1; i >= 0; i-- {
		code = fmt.Sprintf(`import "boru:vm" %s %s Vm.run-with`, sandboxPolicy(depths[i]), core.CanonValue(core.NewString(code)))
	}
	return code
}

func wantSandboxRefusal(t *testing.T, what string, err error, word string, deep, allowed int) {
	t.Helper()
	// The refusal itself, unwrapped: it leaves through every sandbox on the
	// way out as the one error.
	be, ok := err.(*core.BoruError)
	if !ok {
		t.Fatalf("%s: err = %T %.300v, want the refusal, unwrapped", what, err, err)
	}
	wantCoded(t, what, err, "evaluation_limit",
		fmt.Sprintf("%s: sandbox nested %d deep — the policy allows %d (limits.maxSubEngineDepth)", word, deep, allowed))
	if !strings.Contains(be.Hint, "runs itself in a sandbox") {
		t.Errorf("%s: the refusal's hint does not say what to look for: %q", what, be.Hint)
	}
}

func TestSandboxesNestToThePolicysDepth(t *testing.T) {
	// The program of NUR536: it runs itself in a sandbox, under a policy
	// that lets the sandboxed program do the same and says nothing of how
	// deep. Eight are run, one inside another, and the ninth is refused.
	out, err := levelsRun(t, 0, nil, sandboxDive(7))
	if err != nil || rendered(out) != `7` {
		t.Fatalf("eight sandboxes, one inside another: %s / %v, want 7", rendered(out), err)
	}
	_, err = levelsRun(t, 0, nil, sandboxDive(8))
	wantSandboxRefusal(t, "nine sandboxes, one inside another", err, "Vm.run-with", 9, 8)
	// Without end, it is the same ninth.
	_, err = levelsRun(t, 0, nil, sandboxDive(1_000_000))
	wantSandboxRefusal(t, "a program that runs itself in a sandbox, a million times over", err, "Vm.run-with", 9, 8)
	// The refusal is an ordinary error to the program that asked.
	out, err = levelsRun(t, 0, nil, "do [ "+sandboxDive(8)+" ] error [ dot code ]")
	if err != nil || rendered(out) != "evaluation_limit" {
		t.Fatalf("the ninth sandbox, trapped: %s / %v, want its code", rendered(out), err)
	}

	// A policy may say how deep. A smaller limit…
	out, err = levelsRun(t, 0, nil, sandboxDiveUnder(2, 3))
	if err != nil || rendered(out) != `7` {
		t.Fatalf("three sandboxes under a limit of three: %s / %v, want 7", rendered(out), err)
	}
	_, err = levelsRun(t, 0, nil, sandboxDiveUnder(3, 3))
	wantSandboxRefusal(t, "four sandboxes under a limit of three", err, "Vm.run-with", 4, 3)
	// …and a larger one, where every sandbox on the way down is given it.
	out, err = levelsRun(t, 0, nil, sandboxDiveUnder(11, 12))
	if err != nil || rendered(out) != `7` {
		t.Fatalf("twelve sandboxes under a limit of twelve: %s / %v, want 7", rendered(out), err)
	}
	_, err = levelsRun(t, 0, nil, sandboxDiveUnder(12, 12))
	wantSandboxRefusal(t, "thirteen sandboxes under a limit of twelve", err, "Vm.run-with", 13, 12)

	// The first sandbox is counted too, under the policy it is given.
	out, err = levelsRun(t, 0, nil, sandboxChain(`7`, 1))
	if err != nil || rendered(out) != `7` {
		t.Fatalf("one sandbox under a limit of one: %s / %v, want 7", rendered(out), err)
	}
	_, err = levelsRun(t, 0, nil, sandboxChain(`7`, 1, 1))
	wantSandboxRefusal(t, "two sandboxes under a limit of one", err, "Vm.run-with", 2, 1)

	// A sandbox cannot give what it runs more depth than it was given: the
	// limit is the smallest on the way down.
	out, err = levelsRun(t, 0, nil, sandboxChain(`7`, 2, 50))
	if err != nil || rendered(out) != `7` {
		t.Fatalf("two sandboxes, the outer limited to two: %s / %v, want 7", rendered(out), err)
	}
	_, err = levelsRun(t, 0, nil, sandboxChain(`7`, 2, 50, 50))
	wantSandboxRefusal(t, "three sandboxes, the outer limited to two and the inner to fifty", err, "Vm.run-with", 3, 2)
	// A policy that sets no limit sets the default, so a larger one reaches
	// only as far down as it is repeated: one sandbox under twelve, and the
	// self-running program under none inside it.
	out, err = levelsRun(t, 0, nil, sandboxChain(sandboxDive(6), 12))
	if err != nil || rendered(out) != `7` {
		t.Fatalf("eight sandboxes, the outermost limited to twelve: %s / %v, want 7", rendered(out), err)
	}
	_, err = levelsRun(t, 0, nil, sandboxChain(sandboxDive(7), 12))
	wantSandboxRefusal(t, "nine sandboxes, only the outermost limited to twelve", err, "Vm.run-with", 9, 8)
	// A limit below one allows no sandbox at all.
	_, err = levelsRun(t, 0, nil, sandboxChain(`7`, -1))
	wantSandboxRefusal(t, "one sandbox under a limit of minus one", err, "Vm.run-with", 1, -1)
}

func TestSandboxDepthIsOfSandboxesInProgress(t *testing.T) {
	// Depth is what is in progress, not what has been run: sandboxes one
	// after another are each the first, however many there are…
	a := levelsHost(t, 0, nil)
	out, err := levelsOn(t, a, `import "boru:vm" `+strings.Repeat(`(Vm.run "1 add 1") `, 20))
	if want := strings.TrimSpace(strings.Repeat("2 ", 20)); err != nil || rendered(out) != want {
		t.Fatalf("twenty sandboxes, one after another: %s / %v", rendered(out), err)
	}
	// …a sandbox whose program fails has left as surely as one whose
	// program ends…
	out, err = levelsOn(t, a, `import "boru:vm" `+strings.Repeat(`(do [ Vm.run "raise 'no'" ] error [ drop 0 ]) `, 20)+`(Vm.run "1 add 1")`)
	if want := strings.Repeat("0 ", 20) + "2"; err != nil || rendered(out) != want {
		t.Fatalf("twenty failing sandboxes and one more: %s / %v", rendered(out), err)
	}
	// …and so has every sandbox a refusal came out through.
	_, err = levelsOn(t, a, sandboxDive(8))
	wantSandboxRefusal(t, "nine sandboxes, one inside another", err, "Vm.run-with", 9, 8)
	out, err = levelsOn(t, a, sandboxDive(7))
	if err != nil || rendered(out) != `7` {
		t.Fatalf("eight sandboxes after nine were refused: %s / %v, want 7", rendered(out), err)
	}

	// Each word that runs a program in a sandbox is counted: Vm.run and its
	// named profiles under a caller that has no depth left…
	for _, word := range []string{"Vm.run", "Vm.run-sandbox", "Vm.run-compute"} {
		inner := `import "boru:vm" ` + word + ` "1 add 2"`
		out, err = levelsRun(t, 0, nil, sandboxChain(inner, 2))
		if err != nil || rendered(out) != `3` {
			t.Fatalf("%s, one sandbox down under a limit of two: %s / %v, want 3", word, rendered(out), err)
		}
		_, err = levelsRun(t, 0, nil, sandboxChain(inner, 2, 2))
		wantSandboxRefusal(t, word+", two sandboxes down under a limit of two", err, word, 3, 2)
	}
	// …and Vm.check, which builds a sandbox's registry to analyse a
	// program in, and runs there what the check pass runs for real.
	check := `import "boru:vm" (Vm.check "1 add 2") dot ok`
	out, err = levelsRun(t, 0, nil, sandboxChain(check, 2))
	if err != nil || rendered(out) != `true` {
		t.Fatalf("Vm.check, one sandbox down under a limit of two: %s / %v, want true", rendered(out), err)
	}
	_, err = levelsRun(t, 0, nil, sandboxChain(check, 2, 2))
	wantSandboxRefusal(t, "Vm.check, two sandboxes down under a limit of two", err, "Vm.check", 3, 2)
	// Vm.parse runs nothing and is no sandbox.
	out, err = levelsRun(t, 0, nil, sandboxChain(`import "boru:vm" size (Vm.parse "1 add 2")`, 2, 2))
	if err != nil || rendered(out) != `3` {
		t.Fatalf("Vm.parse, two sandboxes down under a limit of two: %s / %v, want 3", rendered(out), err)
	}
}

// branchDive is sandboxDive with every sandbox run from a branch `await`
// waits for: the program runs itself in a sandbox, in a branch, `depth`
// times over, and answers 7 from the innermost — in one list for each await
// on the way out.
func branchDive(depth int) string {
	body := `import "boru:vm" import "boru:time-util" TimeUtil.await [[ ` + sandboxPolicy(0) +
		" (if (n gt 0) [ `def n ${n sub 1} def d ${canon d} ${d}` ] [ \"7\" ]) Vm.run-with ]]"
	return fmt.Sprintf("def n %d def d '%s' %s", depth, body, body)
}

func TestABranchIsNestedWhereAwaitStands(t *testing.T) {
	// await waits for its branches, so what a branch nests is nested in the
	// call that awaits it. A function that calls itself in a branch counted
	// each branch from nothing, and went down until the host was out of
	// memory: 3.7 GB at twenty thousand levels, and still going.
	recur := `import "boru:time-util" def f fn [[n:Integer][Any][ if (n gt 0) [ TimeUtil.await [[ f (n sub 1) ]] ] [ 0 ] ]] f %d`
	out, err := levelsRun(t, nestingTestLimit, nil, fmt.Sprintf(recur, 5))
	if err != nil || rendered(out) != `[[[[[0]]]]]` {
		t.Fatalf("five branches, one inside another: %s / %v, want [[[[[0]]]]]", rendered(out), err)
	}
	// The branch with no room fails, and await answers a failed branch
	// with the Error value: every level above hands it up as its answer.
	out, err = levelsRun(t, nestingTestLimit, nil, fmt.Sprintf(recur, 200))
	wantErrorValue(t, "two hundred branches, one inside another", out, err, "evaluation_limit", "nested too deeply")

	// The sandboxes in progress go with it: a program that runs itself in
	// a sandbox from inside a branch is nine sandboxes deep at the ninth,
	// not one sandbox deep in nine branches.
	out, err = levelsRun(t, 0, nil, branchDive(7))
	if want := strings.Repeat("[", 8) + "7" + strings.Repeat("]", 8); err != nil || rendered(out) != want {
		t.Fatalf("eight sandboxes, each in a branch of the one before: %s / %v, want %s", rendered(out), err, want)
	}
	out, err = levelsRun(t, 0, nil, branchDive(8))
	wantErrorValue(t, "nine sandboxes, each in a branch of the one before", out, err, "evaluation_limit",
		"Vm.run-with: sandbox nested 9 deep — the policy allows 8")

	// Branches side by side are each nested in the await, not in each
	// other: every one of them may go as deep as the first. Each counts on
	// a count of its own, from the goroutine that runs it.
	side := `import "boru:vm" import "boru:time-util" TimeUtil.await [` +
		strings.Repeat(`[ `+sandboxChain(`7`, 2, 2)+` ] `, 6) + `]`
	out, err = levelsRun(t, 0, nil, side)
	if want := "[" + strings.TrimSpace(strings.Repeat("7 ", 6)) + "]"; err != nil || rendered(out) != want {
		t.Fatalf("six branches, each two sandboxes deep under a limit of two: %s / %v, want %s", rendered(out), err, want)
	}
}

// leftBehind is levelsHost with three words more in every file's body, for
// a branch its `await` goes on without:
//
//	once    true the first time it is called, false after
//	gate    returns when the test opens it
//	report  hands what it is given to the test, rendered
//
// A file's body runs on a registry of its own, which the host seeds as it
// seeds every module's (Modules.InitFunc): that is where the words are put.
type leftBehind struct {
	a        *lang.Boru
	open     chan struct{}
	reported chan string
}

func newLeftBehind(t *testing.T, files map[string]string) *leftBehind {
	t.Helper()
	h := &leftBehind{a: levelsHost(t, 0, files), open: make(chan struct{}), reported: make(chan string, 1)}
	var called atomic.Bool
	word := func(name string, args, returns []*native.Type, fn func(args []native.Value) []native.Value) native.NativeFunc {
		return native.NativeFunc{Name: name, Signatures: []native.Signature{{
			Args: args, Returns: returns, BarrierPos: -1,
			Impl: native.Go(func(args []native.Value, _ map[string]native.Value, _ []native.Value, _ *native.Registry) ([]native.Value, error) {
				return fn(args), nil
			}),
		}}}
	}
	words := []native.NativeFunc{
		word("once", nil, []*native.Type{native.TBoolean}, func([]native.Value) []native.Value {
			return []native.Value{native.NewBoolean(!called.Swap(true))}
		}),
		word("gate", nil, []*native.Type{}, func([]native.Value) []native.Value {
			<-h.open
			return nil
		}),
		word("report", []*native.Type{native.TAny}, []*native.Type{}, func(args []native.Value) []native.Value {
			h.reported <- args[0].String()
			return nil
		}),
	}
	modules := h.a.NativeRegistry().Modules
	seed := modules.InitFunc
	modules.InitFunc = func(child *native.Registry) {
		seed(child)
		for _, w := range words {
			child.RegisterNativeFunc(w)
		}
	}
	return h
}

func TestABranchAwaitGoesOnWithoutCountsFromNothing(t *testing.T) {
	// `await` in modes 'first and 'any has its answer when one branch is
	// done, and goes on with the others still running. What it stood in —
	// the file whose body called it, a sandbox, the runs — ends behind it,
	// and a branch that went on counting them was refused for work that is
	// sound.
	for _, mode := range []string{"first", "any"} {
		t.Run(mode, func(t *testing.T) {
			// The file's body awaits two branches and has its answer from
			// the first. The second is still at the gate when the body is
			// done and the file's import is over; let through, it imports
			// the file — which nothing is importing any longer. (The file
			// awaits only the first time it is loaded, or the branch's
			// import would leave a branch behind in turn, without end.)
			file := "import \"boru:time-util\"\n" +
				"def r (if (once) [ TimeUtil.await {mode:'" + mode + "'} [ [1] " +
				"[ gate report (do [ import \"./g.boru\" G.v ] error [ dot code ]) ] ] ] [ 0 ])\n" +
				"export \"G\" { v: 5 r: r }\n"
			h := newLeftBehind(t, map[string]string{"g.boru": file})
			out, err := levelsOn(t, h.a, `import "./g.boru" G.r`)
			if err != nil || rendered(out) != "1" {
				t.Fatalf("a file whose body awaits two branches, one of them held at a gate: %s / %v, want the other's 1", rendered(out), err)
			}
			close(h.open)
			if got := <-h.reported; got != "5" {
				t.Fatalf("a branch its await went on without imported the file the await stood in, "+
					"when that import was over: it reports %s, want the file's 5", got)
			}

			// While await still waits — one branch, and no answer before it
			// is done — the file's import is in progress for the branch, in
			// these modes as in the others.
			held := "import \"boru:time-util\"\n" +
				"def r (TimeUtil.await {mode:'" + mode + "'} [[ import \"./w.boru\" 1 ]])\n" +
				"export \"W\" { r: r }\n"
			out, err = levelsRun(t, 0, map[string]string{"w.boru": held}, `import "./w.boru" W.r`)
			wantErrorValue(t, "a file imported from the one branch its body waits for", out, err, "import_cycle",
				fmt.Sprintf("%q is already being imported — %s", "./w.boru", trail("w.boru", "w.boru")))
		})
	}
}
