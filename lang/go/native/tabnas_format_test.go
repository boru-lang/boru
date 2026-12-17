package native

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	format "github.com/boru-lang/boru/pure/format/go"
)

// readMem runs `read path [opts]` against an in-memory FS seeded with one file.
func readMem(t *testing.T, path string, content string, opts ...Value) []Value {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	mem := capabilities.NewMem()
	mem.Files[filepath.Clean(filepath.FromSlash(path))] = []byte(content)
	SetHostFileOps(r, mem)
	tokens := []Value{NewWord("read"), pathV(path)}
	tokens = append(tokens, opts...)
	return runBoru(t, r, tokens)
}

func TestEngineReadINIByExtension(t *testing.T) {
	res := readMem(t, "conf.ini", "a = 1\n[sec]\nx = true")
	if len(res) != 1 || !res[0].Parent().Equal(TMap) {
		t.Fatalf("read .ini = %v, want a Map", res)
	}
	m, _ := AsMap(res[0])
	secV, ok := m.Get("sec")
	if !ok {
		t.Fatal("missing [sec] section")
	}
	sec, _ := AsMap(secV)
	xv, ok := sec.Get("x")
	if !ok {
		t.Fatal("missing sec.x")
	}
	if b, _ := AsBoolean(xv); !xv.Parent().ConformsTo(TBoolean) || !b {
		t.Errorf("sec.x = %v, want Boolean true", xv)
	}
}

func TestEngineReadYAMLAndTOML(t *testing.T) {
	for _, tc := range []struct{ path, content string }{
		{"d.yaml", "b: hi"},
		{"d.yml", "b: hi"},
		{"e.toml", `b = "hi"`},
	} {
		res := readMem(t, tc.path, tc.content)
		if len(res) != 1 || !res[0].Parent().Equal(TMap) {
			t.Fatalf("read %s = %v, want a Map", tc.path, res)
		}
		m, _ := AsMap(res[0])
		bv, ok := m.Get("b")
		if !ok {
			t.Fatalf("%s missing key b", tc.path)
		}
		if s, _ := AsString(bv); s != "hi" {
			t.Errorf("%s b = %q, want hi", tc.path, s)
		}
	}
}

func TestEngineReadXMLByExtension(t *testing.T) {
	res := readMem(t, "doc.xml", "<r><a>1</a></r>")
	if len(res) != 1 {
		t.Fatalf("read .xml = %v", res)
	}
	if got := res[0].String(); got != "<r><a>1</a></r>" {
		t.Errorf("read .xml rendered %q, want <r><a>1</a></r>", got)
	}
}

func TestEngineReadFmtOverride(t *testing.T) {
	// {fmt:'text'} forces text even though the extension maps to ini.
	opts := NewOrderedMap()
	opts.Set("fmt", NewString("text"))
	res := readMem(t, "x.ini", "b = hello", NewMap(opts))
	if len(res) != 1 {
		t.Fatalf("read = %v", res)
	}
	if s, _ := AsString(res[0]); s != "b = hello" {
		t.Errorf("fmt:text override = %q, want raw 'b = hello'", s)
	}
}

func TestEngineReadUnknownFmt(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	mem := capabilities.NewMem()
	mem.Files["x.dat"] = []byte("x")
	SetHostFileOps(r, mem)
	opts := NewOrderedMap()
	opts.Set("fmt", NewString("nonesuch"))
	err = runBoruError(t, r, []Value{NewWord("read"), pathV("x.dat"), NewMap(opts)})
	if err == nil || !strings.Contains(err.Error(), "unknown format") {
		t.Errorf("err = %v, want 'unknown format'", err)
	}
}

func TestEngineWriteReadOnlyFormat(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	mem := capabilities.NewMem()
	SetHostFileOps(r, mem)
	opts := NewOrderedMap()
	opts.Set("fmt", NewString("xml"))
	err = runBoruError(t, r, []Value{NewWord("write"), pathV("out.xml"), NewString("<r/>"), NewMap(opts)})
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("write {fmt:xml} err = %v, want read-only", err)
	}
	if _, wrote := mem.Files["out.xml"]; wrote {
		t.Error("read-only write should not have created the file")
	}
}

// panicEncodeFormat is a read-only Format whose Encode panics. write must
// reject an explicit {fmt:…} that resolves to it via the ReadOnly marker —
// WITHOUT ever executing Encode (PR #169 review: validation must not run
// arbitrary host encoders).
type panicEncodeFormat struct{}

func (panicEncodeFormat) Decode(string) ([]Value, error) { return nil, nil }
func (panicEncodeFormat) Encode(Value) (string, error) {
	panic("Encode must not be called during write validation")
}
func (panicEncodeFormat) ReadOnly() bool { return true }

// TestWriteReadOnlyDoesNotInvokeEncode: an explicit read-only {fmt:…} is
// rejected via the marker, and the format's Encode is never executed (no
// panic), nor is the file written.
func TestWriteReadOnlyDoesNotInvokeEncode(t *testing.T) {
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("write validation invoked Encode (panic: %v)", rec)
		}
	}()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	mem := capabilities.NewMem()
	SetHostFileOps(r, mem)
	HostFormats(r)["spy"] = panicEncodeFormat{}
	opts := NewOrderedMap()
	opts.Set("fmt", NewString("spy"))
	err = runBoruError(t, r, []Value{NewWord("write"), pathV("out.spy"), NewString("x"), NewMap(opts)})
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("write {fmt:spy} err = %v, want read-only", err)
	}
	if _, wrote := mem.Files["out.spy"]; wrote {
		t.Error("read-only write should not have created the file")
	}
}

// TestFormatFromExtHostOverride: the extension map is host-overridable in
// place, and many-to-one defaults resolve.
func TestFormatFromExtHostOverride(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	// Many-to-one defaults.
	for _, tc := range []struct{ path, want string }{
		{"a.ini", "ini"}, {"a.cfg", "ini"}, {"a.conf", "ini"},
		{"a.yml", "yaml"}, {"a.yaml", "yaml"}, {"a.bogus", ""},
	} {
		if got := formatFromExt(r, tc.path); got != tc.want {
			t.Errorf("formatFromExt(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
	// Host override: map .bogus → text in place.
	HostExtensions(r)["bogus"] = "text"
	if got := formatFromExt(r, "a.bogus"); got != "text" {
		t.Errorf("after override formatFromExt(a.bogus) = %q, want text", got)
	}
}

// TestRegisterFormatBothRegistries: RegisterFormat installs the format under
// its name AND maps each extension to it.
func TestRegisterFormatBothRegistries(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	f := &format.TextFormat{}
	if err := RegisterFormat(r, "myfmt", f, ".mine", "MY2"); err != nil {
		t.Fatalf("RegisterFormat: %v", err)
	}
	if _, ok := HostFormats(r)["myfmt"]; !ok {
		t.Error("format not installed under name")
	}
	if got := formatFromExt(r, "x.mine"); got != "myfmt" {
		t.Errorf("ext .mine = %q, want myfmt", got)
	}
	if got := formatFromExt(r, "x.my2"); got != "myfmt" {
		t.Errorf("ext .MY2 (lowercased) = %q, want myfmt", got)
	}
}
