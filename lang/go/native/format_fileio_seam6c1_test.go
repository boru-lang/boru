package native

import (
	"errors"
	"strings"
	"testing"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	format "github.com/boru-lang/boru/pure/format/go"
)

// Wave-6 coverage for format.go (RegisterFormat's guards) and fileio.go
// (doRead / doWrite error arms). The format module's tests hold the
// decoders' error arms and the delimited helpers.

func TestRegisterFormatGuardArms(t *testing.T) {
	// Empty name declined.
	r := seam5Reg(t)
	if err := RegisterFormat(r, "", &format.TextFormat{}); err == nil ||
		!strings.Contains(err.Error(), "name must not be empty") {
		t.Fatalf("expected empty-name error, got %v", err)
	}

	// No formats capability installed (bare registry).
	bare, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := RegisterFormat(bare, "foo", &format.TextFormat{}); err == nil ||
		!strings.Contains(err.Error(), "formats capability not installed") {
		t.Fatalf("expected capability error, got %v", err)
	}

	// Extensions slot empty → RegisterFormat lazily installs defaults.
	if _, err := r.Capabilities.Delete(CapExtensions); err != nil {
		t.Fatal(err)
	}
	if err := RegisterFormat(r, "foo", &format.TextFormat{}, ".Foo"); err != nil {
		t.Fatal(err)
	}
	em := HostExtensions(r)
	if em == nil || em["foo"] != "foo" {
		t.Fatalf("expected lazily-installed extension map with foo, got %v", em)
	}
}

// failingReader always errors.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("stdin broke") }

// failingWriter always errors.
type failingWriter struct{}

func (failingWriter) Write(p []byte) (int, error) { return 0, errors.New("stdout broke") }

func TestDoReadErrorAndOptsArms(t *testing.T) {
	r := seam5Reg(t)
	mem := capabilities.NewMem()
	SetHostFileOps(r, mem)

	// stdin read failure.
	r.Input = failingReader{}
	if _, err := doRead(r, pathStdin, "utf8", "text", "lf", nil, SrcPos{}); err == nil ||
		!strings.Contains(err.Error(), "stdin broke") {
		t.Fatalf("expected stdin error, got %v", err)
	}

	// DecodeOpts path: an opts-aware format (tabnas ini) with parser opts.
	if err := mem.WriteFile("conf.ini", []byte("[a]\nb=1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := doRead(r, "conf.ini", "utf8", "ini", "lf", map[string]any{"bogus": true}, SrcPos{})
	if err != nil {
		t.Fatalf("ini DecodeOpts: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected one decoded value, got %d", len(out))
	}

	// Decoder failure: invalid json content.
	if err := mem.WriteFile("bad.json", []byte("{bad"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := doRead(r, "bad.json", "utf8", "json", "lf", nil, SrcPos{}); err == nil ||
		!strings.Contains(err.Error(), "read:") {
		t.Fatalf("expected decode error, got %v", err)
	}
}

func TestDoReadSQLiteArms(t *testing.T) {
	r := seam5Reg(t)
	mem := capabilities.NewMem()
	SetHostFileOps(r, mem)

	// Backslash in the path: the table name derives from the basename.
	if err := mem.WriteFile(`C:\data\planets.csv`, []byte("a,b\n1,2\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := doRead(r, `C:\data\planets.csv`, "utf8", "csv", "lf", nil, SrcPos{})
	if err != nil {
		t.Fatal(err)
	}
	td, ok := out[0].Data().(TableData)
	if !ok || td.TableName != "planets" {
		t.Fatalf("expected sqlite-backed table 'planets', got %#v", out[0].Data())
	}

	// StoreTable failure: a closed store must surface the error.
	if err := HostSQLite(r).Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := doRead(r, `C:\data\planets.csv`, "utf8", "csv", "lf", nil, SrcPos{}); err == nil ||
		!strings.Contains(err.Error(), "sqlite store") {
		t.Fatalf("expected sqlite store error, got %v", err)
	}
}

func TestDoWriteStdoutError(t *testing.T) {
	r := seam5Reg(t)
	r.Output = failingWriter{}
	if _, err := doWrite(r, pathStdout, "content", "utf8", "text", "write", "lf", false, false, SrcPos{}); err == nil ||
		!strings.Contains(err.Error(), "stdout broke") {
		t.Fatalf("expected stdout write error, got %v", err)
	}
	// Positive pair: stderr writes still succeed with a healthy writer.
	out, err := doWrite(r, pathStderr, "content", "utf8", "text", "write", "lf", false, false, SrcPos{})
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := AsString(out[0]); s != pathStderr {
		t.Fatalf("expected path echo, got %v", out[0])
	}
}
