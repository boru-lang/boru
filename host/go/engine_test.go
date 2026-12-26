package host_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// The zero Options are the bottom of the stack: the kernel's values and no
// word, so a host starts from nothing and adds what it means to offer.
func TestZeroOptionsAreTheKernelAlone(t *testing.T) {
	e, err := host.New(host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.Eval(context.Background(), `1 "two" [3]`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := render(out), `1 'two' [3]`; got != want {
		t.Errorf("results %s, want %s", got, want)
	}
	if be := fails(t, e, `1 add 2`); be.Code != "undefined_word" {
		t.Errorf("code %s, want undefined_word: the kernel has no add", be.Code)
	}
	if e.Registry() == nil {
		t.Error("Registry() is nil")
	}
	if got := e.Diagnostics(); got != nil {
		t.Errorf("Diagnostics() before any check: %v, want nil", got)
	}
}

func TestEvalRunsWithTheSetsInstalled(t *testing.T) {
	e := engine(t, host.Options{})
	const fact = `def fact fn [[n:Integer] [Integer] [if (n lte 1) [1] [n mul (fact (n sub 1))]]]  fact 20`
	if got, want := eval(t, e, fact), `2432902008176640000`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// What a source defines stays defined for the next.
	eval(t, e, `def twice fn [[n:Integer] [Integer] [n mul 2]]`)
	if got, want := eval(t, e, `twice 21`), `42`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestNewRefusesANilSet(t *testing.T) {
	for name, o := range map[string]host.Options{
		"install": {Install: []host.Set{nil}},
		"grant":   {Grant: []host.Set{nil}},
	} {
		_, err := host.New(o)
		if err == nil {
			t.Fatalf("%s: New accepted a nil set", name)
		}
		if be := coded(t, err); be.Code != "host_error" || !strings.Contains(be.Detail, "nil set") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNewReportsASetThatFails(t *testing.T) {
	plain := errors.New("no licence")
	_, err := host.New(host.Options{Install: []host.Set{func(*host.Registry) error { return plain }}})
	if err == nil {
		t.Fatal("New passed a failing set")
	}
	if err != plain {
		t.Errorf("a set's error: got %v, want it as the set returned it", err)
	}

	own := &core.BoruError{Code: "permission_denied", Detail: "not here"}
	_, err = host.New(host.Options{Grant: []host.Set{func(*host.Registry) error { return own }}})
	if err != error(own) {
		t.Errorf("a set's own boru error: got %v, want it unchanged", err)
	}
}

// The options are the engine's from New on: a host that reuses its slice
// of sets changes no engine it has built.
func TestNewCopiesTheSets(t *testing.T) {
	sets := append([]host.Set{}, language...)
	e, err := host.New(host.Options{Install: sets})
	if err != nil {
		t.Fatal(err)
	}
	sets[0] = func(*host.Registry) error { return errors.New("changed after New") }
	// A module body's registry is built from the engine's sets, later.
	if got, want := eval(t, e, `import module [export "M" {x: 1}]  M.x`), `1`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestStreamsAreTheHosts(t *testing.T) {
	var out, errOut bytes.Buffer
	e := engine(t, host.Options{In: strings.NewReader("typed"), Out: &out, Err: &errOut})
	must(t, e.Command("echo", host.Args(), func(c *host.Call) error {
		text, err := io.ReadAll(c.In())
		if err != nil {
			return err
		}
		fmt.Fprintf(c.Out(), "out:%s", text)
		fmt.Fprintf(c.ErrOut(), "err:%s", text)
		return nil
	}))
	eval(t, e, `echo`)
	if got, want := out.String()+" "+errOut.String(), "out:typed err:typed"; got != want {
		t.Errorf("streams: %q, want %q", got, want)
	}
}

// With no stream passed, a word reads an input at its end and writes
// nowhere: nothing reaches the process's own streams.
func TestStreamsDefaultToNothing(t *testing.T) {
	e := engine(t, host.Options{})
	var read string
	must(t, e.Command("echo", host.Args(), func(c *host.Call) error {
		text, err := io.ReadAll(c.In())
		read = "read:" + string(text)
		fmt.Fprint(c.Out(), "discarded")
		fmt.Fprint(c.ErrOut(), "discarded")
		return err
	}))
	eval(t, e, `echo`)
	if read != "read:" {
		t.Errorf("input: %q, want an input at its end", read)
	}
	if e.Registry().Output != io.Discard || e.Registry().ErrOutput != io.Discard {
		t.Error("output is not discarded by default")
	}
}

func TestStepLimit(t *testing.T) {
	e := engine(t, host.Options{Limits: host.Limits{Steps: 1000}})
	be := fails(t, e, `while [true] []`)
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "step limit of 1000") {
		t.Errorf("%v", be)
	}
	// The limit is each run's: the next starts from nothing.
	if got := eval(t, e, `1 add 2`); got != "3" {
		t.Errorf("after a bounded run: %s", got)
	}
}

func TestDepthLimit(t *testing.T) {
	// Each level calls the next from inside an error handler, which is a
	// run of its own: twenty at once is as deep as this host lets a
	// program go.
	const deep = `def f fn [[n:Integer][Any][ if (n gt 0) [ do [ raise 'x' ] error [ drop f (n sub 1) ] ] [ 0 ] ]] f %d`
	e := engine(t, host.Options{Limits: host.Limits{Depth: 20}})
	if got := eval(t, e, fmt.Sprintf(deep, 5)); got != "0" {
		t.Errorf("five levels: %s, want 0", got)
	}
	be := fails(t, e, fmt.Sprintf(deep, 200))
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "nested too deeply") {
		t.Errorf("two hundred levels: %v", be)
	}
}

func TestSourceLimit(t *testing.T) {
	e := engine(t, host.Options{Limits: host.Limits{SourceBytes: 16}})
	if got := eval(t, e, `1 add 2`); got != "3" {
		t.Errorf("a short source: %s", got)
	}
	long := strings.Repeat("1 ", 9)
	be := fails(t, e, long)
	if be.Code != "evaluation_limit" || be.Detail != "the source is 18 bytes, past the host's limit of 16" {
		t.Errorf("%v", be)
	}
	if _, err := e.Check(context.Background(), long); err == nil || coded(t, err).Code != "evaluation_limit" {
		t.Errorf("Check of a long source: %v", err)
	}
}

func TestParseErrorsAreBoruErrors(t *testing.T) {
	e := engine(t, host.Options{})
	if be := fails(t, e, `[1 2`); be.Code != "unfinished_input" {
		t.Errorf("code %s, want unfinished_input", be.Code)
	}
	if be := fails(t, e, `1 )`); be.Code != "syntax_error" {
		t.Errorf("code %s, want syntax_error", be.Code)
	}
}

// A word whose Go code returns an error with no code reaches the host as
// the one error type, with the word's own error behind it, at the word
// that failed.
func TestAPlainErrorIsWrapped(t *testing.T) {
	plain := errors.New("disk on fire")
	raw := func(r *host.Registry) error {
		r.RegisterNativeFunc(core.NativeFunc{Name: "burn", Signatures: []core.Signature{{
			Args: []*core.Type{}, Returns: []*core.Type{}, BarrierPos: core.BarrierAllForward,
			Impl: core.Go(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
				return nil, plain
			}),
		}}})
		return nil
	}
	for _, check := range []bool{false, true} {
		e := engine(t, host.Options{Install: []host.Set{raw}, Check: check, Modules: pure.NativeResolver(puremods.All()...)})
		be := fails(t, e, "1 add 2\n  burn")
		if be.Code != "runtime_error" || be.Detail != "disk on fire" || !errors.Is(be, plain) {
			t.Errorf("check %v: %v", check, be)
		}
		if be.Row != 2 || be.Col != 3 {
			t.Errorf("check %v: placed at %d:%d, want the word at 2:3", check, be.Row, be.Col)
		}
		if want := "  2 |   burn\n        ^^^^ disk on fire"; !strings.Contains(be.Error(), want) {
			t.Errorf("check %v: the report does not draw the line:\n%s", check, be.Error())
		}

		// Inside a function of the program's, the word in its body.
		be = fails(t, e, `def f fn [[n:Integer] [Integer] [burn n]]  f 3`)
		if be.Code != "runtime_error" || be.Row != 1 || be.Col != 34 {
			t.Errorf("check %v: in a function: [%s] at %d:%d, want runtime_error at 1:34", check, be.Code, be.Row, be.Col)
		}

		// Inside a module's function, the call in the program.
		be = fails(t, e, `import module [export "M" {f: (fn [[n:Integer] [Integer] [burn n]])}]  M.f 2`)
		if be.Code != "runtime_error" || be.Row != 1 || be.Col != 72 {
			t.Errorf("check %v: in a module's function: [%s] at %d:%d, want runtime_error at 1:72", check, be.Code, be.Row, be.Col)
		}

		// A word of the language's own that answers an error with no code.
		be = fails(t, e, `1  import "boru:nosuch"`)
		if be.Code != "runtime_error" || be.Row != 1 || be.Col != 4 || !strings.Contains(be.Detail, "unknown native module: boru:nosuch") {
			t.Errorf("check %v: an import that fails: [%s] at %d:%d %s", check, be.Code, be.Row, be.Col, be.Detail)
		}
	}
}

// A word that wraps a boru error in an error with no code — `import
// module` wraps its body's, to say where it came from — does not hide the
// code: the host gets the boru error, with the wrapper's words in front.
func TestABoruErrorInsideAPlainOneKeepsItsCode(t *testing.T) {
	inner := &core.BoruError{Code: "burnt", Detail: "toast", Notes: []string{"try a lower setting"}}
	native := func(name string, fail func() error) core.NativeFunc {
		return core.NativeFunc{Name: name, Signatures: []core.Signature{{
			Args: []*core.Type{}, Returns: []*core.Type{}, BarrierPos: core.BarrierAllForward,
			Impl: core.Go(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
				return nil, fail()
			}),
		}}}
	}
	raw := func(r *host.Registry) error {
		r.RegisterNativeFunc(native("front", func() error { return fmt.Errorf("while toasting: %w", inner) }))
		r.RegisterNativeFunc(native("behind", func() error { return fmt.Errorf("%w (while toasting)", inner) }))
		return nil
	}
	e := engine(t, host.Options{Install: []host.Set{raw}})
	must(t, e.Command("fail", host.Args(), func(*host.Call) error { return errors.New("no luck") }))

	// The wrapper's words in front, and the place the run had reached,
	// since the error inside had no position of its own.
	be := fails(t, e, `1  front`)
	if be.Code != "burnt" || be.Detail != "while toasting: toast" || be.Row != 1 || be.Col != 4 {
		t.Errorf("words in front: [%s] %q at %d:%d", be.Code, be.Detail, be.Row, be.Col)
	}
	if !errors.Is(be, inner) || len(be.Notes) != 1 {
		t.Errorf("the error inside is not behind the one returned: %v", be)
	}
	if inner.Detail != "toast" || inner.Row != 0 || inner.Cause != nil {
		t.Errorf("the word's own error was changed: %+v", inner)
	}

	// Words the copy cannot carry in front are left out of the detail.
	be = fails(t, e, `behind`)
	if be.Code != "burnt" || be.Detail != "toast" || !errors.Is(be, inner) {
		t.Errorf("words behind: [%s] %q", be.Code, be.Detail)
	}

	// `import module` and its body: the body's error, at its own place.
	be = fails(t, e, `import module [1  fail]`)
	if be.Code != "host_error" || be.Detail != "import module: fail: no luck" || be.Row != 1 || be.Col != 19 {
		t.Errorf("a module body's error: [%s] %q at %d:%d", be.Code, be.Detail, be.Row, be.Col)
	}
	if strings.Count(be.Error(), "-->") != 1 {
		t.Errorf("the report has more than one place:\n%s", be.Error())
	}
}

func TestCancellation(t *testing.T) {
	e := engine(t, host.Options{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := e.Eval(ctx, `1 add 2`)
	if err == nil || coded(t, err).Code != "cancelled" || !errors.Is(err, context.Canceled) {
		t.Errorf("a context already cancelled: %v", err)
	}

	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = e.Eval(ctx, `while [true] []`)
	if err == nil || coded(t, err).Code != "cancelled" || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a deadline: %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the run ended %v after its 20 ms deadline", took)
	}

	// The engine is whole after a run its host ended.
	if got := eval(t, e, `1 add 2`); got != "3" {
		t.Errorf("after a cancelled run: %s", got)
	}
}

func TestModules(t *testing.T) {
	e := engine(t, host.Options{Modules: pure.NativeResolver(puremods.All()...)})
	if got, want := eval(t, e, `import "boru:math-util"  MathUtil.sqrt 4.0`), `2.0`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// A module the host did not offer is not there.
	if be := fails(t, e, `import "boru:io"`); !strings.Contains(be.Detail, "unknown native module: boru:io") {
		t.Errorf("%v", be)
	}
	// With no resolver, no module is.
	bare := engine(t, host.Options{})
	if _, err := bare.Eval(context.Background(), `import "boru:math-util"`); err == nil {
		t.Error("an engine with no resolver imported a module")
	}
}

// A module body runs on a registry built as the program's was: the same
// sets, the host's own words, the importer's streams.
func TestAModuleBodyHasTheProgramsWords(t *testing.T) {
	var out bytes.Buffer
	e := engine(t, host.Options{Out: &out})
	must(t, e.Command("say", host.Args(core.TString), func(c *host.Call) error {
		s, _ := core.AsString(c.Arg(0))
		fmt.Fprintln(c.Out(), s)
		return nil
	}))
	got := eval(t, e, `import module [say "loading"  export "M" {double: (fn [[n:Integer] [Integer] [n mul 2]])}]  M.double 21`)
	if got != "42" || out.String() != "loading\n" {
		t.Errorf("got %s, output %q", got, out.String())
	}
}

// Grants are the program's, not a module body's: a body gets what its
// importer's loader hands down.
func TestGrantsAreTheProgramsAlone(t *testing.T) {
	var granted, installed int
	grant := func(*host.Registry) error { granted++; return nil }
	count := func(*host.Registry) error { installed++; return nil }
	e := engine(t, host.Options{Grant: []host.Set{grant}, Install: []host.Set{count}})
	if granted != 1 || installed != 1 {
		t.Fatalf("after New: granted %d, installed %d, want 1 and 1", granted, installed)
	}
	eval(t, e, `import module [export "M" {x: 1}]  M.x`)
	if granted != 1 || installed != 2 {
		t.Errorf("after an import: granted %d, installed %d, want 1 and 2", granted, installed)
	}
	// The static check's registry is the program's twin: granted too.
	if _, err := e.Check(context.Background(), `1 add 2`); err != nil {
		t.Fatal(err)
	}
	if granted != 2 || installed != 3 {
		t.Errorf("after a check: granted %d, installed %d, want 2 and 3", granted, installed)
	}
}

// A grant sees the streams the host passed, on the registry it is given.
func TestAGrantReadsTheStreamsOffTheRegistry(t *testing.T) {
	var out bytes.Buffer
	var seen []io.Writer
	grant := func(r *host.Registry) error { seen = append(seen, r.Output); return nil }
	e := engine(t, host.Options{Out: &out, Grant: []host.Set{grant}})
	if _, err := e.Check(context.Background(), `1`); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] != io.Writer(&out) || seen[1] != io.Discard {
		t.Errorf("the grant saw %v: want the host's output for the program, none for the check", seen)
	}
}

func TestAModuleBodyThatCannotBeBuiltFailsTheImport(t *testing.T) {
	calls := 0
	once := func(*host.Registry) error {
		if calls++; calls > 1 {
			return errors.New("only one registry")
		}
		return nil
	}
	e := engine(t, host.Options{Install: []host.Set{once}})
	_, err := e.Eval(context.Background(), `import module [export "M" {x: 1}]`)
	if err == nil || !strings.Contains(err.Error(), "only one registry") {
		t.Errorf("import: %v", err)
	}
	coded(t, err)
	// Nor can the static check's registry be built.
	if _, err := e.Check(context.Background(), `1`); err == nil || coded(t, err).Code != "host_error" {
		t.Errorf("Check: %v", err)
	}
}

// sources is a loader of the modules a file holds, as a host installs one:
// its files are a map, by path. It reads a module's source with the parser
// of the registry that imports, which is how praxis's loader of files
// reads one.
type sources map[string]string

// loads is the set that installs the loader.
func (s sources) loads(r *host.Registry) error {
	r.Modules.Loader = s
	return nil
}

func (sources) IsPath(ref string) bool { return strings.HasPrefix(ref, "./") }

func (sources) IsData(*host.Registry, string) bool { return false }

func (sources) Resolve(_ *host.Registry, name string) (string, error) { return "./" + name, nil }

func (s sources) Load(r *host.Registry, path string) (core.ModuleDesc, error) {
	text, ok := s[path]
	if !ok {
		return core.ModuleDesc{}, fmt.Errorf("import: no file %s", path)
	}
	if r.ParseFunc == nil {
		return core.ModuleDesc{}, errors.New("import: parser not configured for file import")
	}
	body, err := r.ParseFunc(text)
	if err != nil {
		return core.ModuleDesc{}, fmt.Errorf("import: parse %s: %w", path, err)
	}
	return pure.RunModuleBody(r, body)
}

func (sources) Read(*host.Registry, string) ([]core.Value, error) {
	return nil, errors.New("import: no data files")
}

// A loader of module files finds the engine's parser on the registry that
// imports: the program's, the one the static check runs on, and a module
// body's, for the file a module's file imports. (An engine set no parser,
// and a host that installed praxis's loader had every import of a file
// refused: "parser not configured for file import".)
func TestALoaderReadsAModulesFileWithTheEnginesParser(t *testing.T) {
	files := sources{
		"./lib.boru":   `export "lib" {twice: (fn [[n:Integer] [Integer] [n mul 2]])}`,
		"./outer.boru": `import "./lib.boru"  export "outer" {four: (lib.twice 2)}`,
	}
	for _, check := range []bool{false, true} {
		e := engine(t, host.Options{Install: []host.Set{files.loads}, Check: check})
		if got := eval(t, e, `import "./lib.boru"  lib.twice 21`); got != "42" {
			t.Errorf("check %v: a module in a file: %s", check, got)
		}
		if got := eval(t, e, `import "./outer.boru"  outer.four`); got != "4" {
			t.Errorf("check %v: a file that imports a file: %s", check, got)
		}
		if be := fails(t, e, `import "./nosuch.boru"`); be.Code != "runtime_error" || be.Detail != "import: no file ./nosuch.boru" {
			t.Errorf("check %v: a file that is not there: %v", check, be)
		}
	}
}

// The limit on a source's size is the parser's on every registry of the
// engine, so it holds for a module's file as it does for what Eval is
// given. The refusal keeps its code under the loader's words.
func TestSourceLimitHoldsForAModulesFile(t *testing.T) {
	files := sources{
		"./small.boru": `export "small" {n: 1}`,
		"./big.boru":   `export "big" {n: 1}` + strings.Repeat(" ", 30),
	}
	for _, check := range []bool{false, true} {
		e := engine(t, host.Options{Install: []host.Set{files.loads}, Limits: host.Limits{SourceBytes: 32}, Check: check})
		if got := eval(t, e, `import "./small.boru"  small.n`); got != "1" {
			t.Errorf("check %v: a file within the limit: %s", check, got)
		}
		be := fails(t, e, `import "./big.boru"`)
		if be.Code != "evaluation_limit" || be.Detail != "import: parse ./big.boru: the source is 49 bytes, past the host's limit of 32" {
			t.Errorf("check %v: a file past the limit: [%s] %s", check, be.Code, be.Detail)
		}
		if be.Row != 1 || be.Col != 1 {
			t.Errorf("check %v: the refusal is at %d:%d, want the import at 1:1", check, be.Row, be.Col)
		}
	}
}

func TestBodyBuilder(t *testing.T) {
	var built *host.Registry
	var build func() (*host.Registry, error)
	grant := func(r *host.Registry) error { build = host.BodyBuilder(r); return nil }
	e := engine(t, host.Options{Grant: []host.Set{grant}})
	must(t, e.Command("ping", host.Args().Returns(core.TString), func(c *host.Call) error {
		c.Return(core.NewString("pong"))
		return nil
	}))
	built, err := build()
	if err != nil {
		t.Fatal(err)
	}
	if built == e.Registry() {
		t.Fatal("the builder returned the program's registry")
	}
	// A body's registry has the sets and the host's words.
	for _, word := range []string{"add", "def", "ping"} {
		if !built.IsBuiltinWord(word) {
			t.Errorf("the built registry has no %s", word)
		}
	}

	// A registry no engine built has no engine to build a body.
	foreign, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.BodyBuilder(foreign)(); err == nil || coded(t, err).Code != "host_error" {
		t.Errorf("a foreign registry: %v", err)
	}

	// Built says which is which: the program's registry and a body's are
	// an engine's, and the foreign one is not.
	if !host.Built(e.Registry()) || !host.Built(built) || host.Built(foreign) {
		t.Errorf("Built: the program's %v, a body's %v, a foreign registry %v; want true, true, false",
			host.Built(e.Registry()), host.Built(built), host.Built(foreign))
	}
}
