package test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	lang "github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// aontu reads an include, @"path", itself: from the disk, past the run's
// file operations and its policy (NUR560). `parse aontu` refuses a source
// that has one unless the run's file access is unrestricted (ruling 17 of
// design/CLI-BASE-LAYER.0.md). These tests pin both sides from a program:
// an unrestricted run reads the included file, and a restricted one is
// refused before aontu reads anything.

// canaryText is the one value of the file an include names. No test source
// spells it, so finding it in a result or an error means the file was read.
const canaryText = "CANARY-aontu-560"

// aontuCanary writes an aontu file on the real disk and returns its path in
// the form a boru string splices: forward slashes, since `\` escapes there.
func aontuCanary(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secret.aontu")
	if err := os.WriteFile(p, []byte(`leak: "`+canaryText+`"`), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(p)
}

// includeOf is a `parse aontu` call whose source includes the file at path.
func includeOf(path string) string {
	return `parse aontu 'a: 1 x: @"` + path + `"'`
}

func newAontuInstance(t *testing.T, opts ...lang.Options) *lang.Boru {
	t.Helper()
	a, err := lang.New(opts...)
	if err != nil {
		t.Fatalf("lang.New: %v", err)
	}
	return a
}

// wantRefusal fails unless err is a BoruError with code, and unless its
// text is free of the included file's content.
func wantRefusal(t *testing.T, err error, code string) {
	t.Helper()
	var be *lang.BoruError
	if !errors.As(err, &be) {
		t.Fatalf("want a %s refusal, got %v", code, err)
	}
	if be.Code != code {
		t.Fatalf("refusal code %q, want %q: %v", be.Code, code, err)
	}
	if strings.Contains(err.Error(), canaryText) {
		t.Fatalf("the refusal carries the included file's content: %v", err)
	}
}

// TestParseLangAontuIncludeUnrestricted pins the read where nothing stands
// between a run and the disk: the default instance's file operations are
// the operating system's own, with no policy.
func TestParseLangAontuIncludeUnrestricted(t *testing.T) {
	a := newAontuInstance(t)
	path := aontuCanary(t)
	got := aStr(t, a, aontuImp+`((`+includeOf(path)+`) get 'x') get 'leak'`)
	if got != canaryText {
		t.Fatalf("unrestricted include: got %v, want %v", got, canaryText)
	}
}

// TestParseLangAontuIncludeRefused pins the refusal under each way a host
// or a program restricts file access. In each the included file exists on
// the disk, so a read would succeed: the refusal comes before it.
func TestParseLangAontuIncludeRefused(t *testing.T) {
	trusted, err := policy.Load("trusted")
	if err != nil {
		t.Fatal(err)
	}
	fileopsOff, err := policy.LoadInline(`{version:1 name:"fileops-off" scopes:{
		global:{words:{default:"allow"}}
		modules:{words:{default:"allow"}}
		fileops:{install:false}
	}}`)
	if err != nil {
		t.Fatal(err)
	}
	path := aontuCanary(t)
	cases := []struct {
		name    string
		opts    []lang.Options
		mem     bool   // the host installs an in-memory file system
		prelude string // the program restricts its own file access first
		code    string
	}{
		// The memory file system holds a file at the included path too:
		// the include is read from neither it nor the disk.
		{name: "memory file system", mem: true, code: "permission_denied"},
		// A policy restricts file access whatever it allows: even trusted,
		// which allows every read, may carry a rule the read would break,
		// and aontu's read would not ask it.
		{name: "trusted policy", opts: []lang.Options{{Policy: trusted}}, code: "permission_denied"},
		{name: "program's memory fs", prelude: `context.__sys.fs set mem true end `, code: "permission_denied"},
		{name: "program's overlay", prelude: `context.__sys.fs set overlay true end `, code: "permission_denied"},
		{name: "no file capability", opts: []lang.Options{{Policy: fileopsOff}}, code: "capability_not_installed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := newAontuInstance(t, c.opts...)
			if c.mem {
				mem := lang.NewMemFileOps()
				mem.Files[filepath.FromSlash(path)] = []byte(`leak: "` + canaryText + `"`)
				a.SetFileOps(mem)
			}
			res, err := a.Run(aontuImp + c.prelude + includeOf(path))
			if err == nil {
				t.Fatalf("include read under %s: %v", c.name, res)
			}
			wantRefusal(t, err, c.code)
			// The same source without the include parses as before.
			if got := aStr(t, a, aontuImp+`(parse aontu 'a: 1') get 'a'`); got != "1" {
				t.Errorf("source with no include under %s: got %v, want 1", c.name, got)
			}
		})
	}
}

// TestParseLangAontuIncludeAnyAt pins how wide the test for an include is:
// any @ in the source counts, so one inside an aontu string is refused
// where an include is. Written \u0040, the same character passes, and the
// parsed string holds an @. (The boru string literal doubles the
// backslash, so aontu, not boru, decodes the escape.)
func TestParseLangAontuIncludeAnyAt(t *testing.T) {
	a := newAontuInstance(t)
	a.SetFileOps(lang.NewMemFileOps())
	_, err := a.Run(aontuImp + `parse aontu 'e: "a@b.c"'`)
	wantRefusal(t, err, "permission_denied")
	if got := aStr(t, a, aontuImp+`(parse aontu 'e: "a\\u0040b.c"') get 'e'`); got != "a@b.c" {
		t.Fatalf(`escaped @: got %v, want a@b.c`, got)
	}
}

// TestParseLangAontuIncludeErrorText pins what a restricted run is told:
// the code, that the source has an include's mark, why it is refused, and
// the ways past it.
func TestParseLangAontuIncludeErrorText(t *testing.T) {
	a := newAontuInstance(t)
	a.SetFileOps(lang.NewMemFileOps())
	_, err := a.Run(aontuImp + includeOf(aontuCanary(t)))
	wantRefusal(t, err, "permission_denied")
	for _, want := range []string{
		"[boru/permission_denied]",
		"contains @, the mark of a file include",
		"the run's file access is restricted",
		"past the run's file operations",
		`write an @ inside an aontu string as \u0040`,
		"run with unrestricted file access",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q lacks %q", err.Error(), want)
		}
	}
}

// TestParseLangAontuIncludeCheckReadsNothing pins the check pass: it folds
// a literal `parse aontu` source to its parsed type, but not one with an
// include, which it would have to read. The fold falls back to the dynamic
// type, with no diagnostic, and the run that follows reads the file as an
// unrestricted run does.
func TestParseLangAontuIncludeCheckReadsNothing(t *testing.T) {
	path := aontuCanary(t)
	cases := []struct{ src, want string }{
		{aontuImp + `parse aontu 'a: 1'`, "Map"},
		{aontuImp + `(parse aontu 'a: 1') get 'a'`, "Integer"},
		{aontuImp + includeOf(path), "dynamic(Any)"},
		{aontuImp + `((` + includeOf(path) + `) get 'x') get 'leak'`, "dynamic(Any)"},
	}
	for _, c := range cases {
		a := newAontuInstance(t)
		res, err := a.Check(c.src)
		if err != nil {
			t.Fatalf("Check(%q): %v", c.src, err)
		}
		if len(res.Diagnostics) != 0 {
			t.Errorf("Check(%q): diagnostics %v", c.src, res.Diagnostics)
		}
		if got := fmt.Sprint(res.Stack); got != "["+c.want+"]" {
			t.Errorf("Check(%q): stack %s, want [%s]", c.src, got, c.want)
		}
	}
	a := newAontuInstance(t)
	if _, err := a.Check(aontuImp + includeOf(path)); err != nil {
		t.Fatal(err)
	}
	if got := aStr(t, a, aontuImp+`((`+includeOf(path)+`) get 'x') get 'leak'`); got != canaryText {
		t.Fatalf("run after check: got %v, want %v", got, canaryText)
	}
}
