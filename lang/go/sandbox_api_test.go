package lang_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// A sandbox (boru:vm) reaches what the program that runs it reaches, less
// what its policy leaves out. A host confines a program by what it gives
// it — file operations of its own, a transport, a clock, streams — and a
// program may confine itself (`__sys.fs`); these tests give a program
// each, run a sandbox under a policy that refuses nothing, and read where
// the sandbox's reads, writes and requests went.

// inSandbox is the program that runs src in a sandbox under a policy that
// refuses nothing, so that what stops the sandbox is what its caller
// reaches and not the sandbox's own policy.
func inSandbox(src string) string {
	return `import "boru:vm" {scopes: {engine: {words: {default: "allow"}}}} ` +
		core.CanonValue(core.NewString(src)) + ` Vm.run-with`
}

// A sandbox reads and writes the files its host gave the program, not the
// operating system's; and under the profile Vm.run runs under it is
// refused them, as it is refused the operating system's.
func TestSandboxReadsAndWritesTheHostsFiles(t *testing.T) {
	a, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	mem := capabilities.NewMem()
	if err := mem.WriteFile("/data.txt", []byte("from the host's files"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.SetFileOps(mem)
	onDisk := filepath.ToSlash(t.TempDir()) + "/written.txt" // spliced into boru source, where `\` escapes

	res, err := a.RunInterp(inSandbox(`import "boru:io" convert String (IO.read (make Pathon "/data.txt"))`))
	if err != nil || len(res) != 1 || fmt.Sprint(res[0]) != "from the host's files" {
		t.Errorf("the sandbox read %v, %v, want the host's file", res, err)
	}
	if _, err := a.RunInterp(inSandbox(`import "boru:io" IO.write (make Pathon "` + onDisk + `") "by the sandbox"`)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(onDisk); err == nil {
		t.Errorf("the sandbox wrote %s on the disk, past the files its host gave the program", onDisk)
	}
	if got, err := mem.ReadFile(onDisk); err != nil || string(got) != "by the sandbox" {
		t.Errorf("the host's files hold %q, %v, want the sandbox's write", got, err)
	}

	_, err = a.RunInterp(`import "boru:vm" Vm.run "import \"boru:io\" IO.read (make Pathon \"/data.txt\")"`)
	if err == nil || !strings.Contains(err.Error(), `fileops.read (policy "sandbox"`) {
		t.Errorf("a read under the sandbox profile: %v, want that profile's refusal", err)
	}
}

// A sandbox's requests go through the transport its host gave the program
// and its clock reads the host's, one sandbox inside another included.
func TestSandboxUsesTheHostsTransportAndClock(t *testing.T) {
	a, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	rt := &stubRoundTripper{}
	a.SetHTTPOps(stubHTTPOps{rt: rt})
	a.SetClock(capabilities.FixedClock{T: time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)})

	res, err := a.RunInterp(inSandbox(`import "boru:net" (convert Map (Net.fetch "https://stub.invalid/in-a-sandbox")).status`))
	if err != nil || len(res) != 1 || fmt.Sprint(res[0]) != "204" {
		t.Fatalf("the sandbox's fetch answered %v, %v, want the stub's 204", res, err)
	}
	if rt.hits != 1 || rt.url != "https://stub.invalid/in-a-sandbox" {
		t.Errorf("the host's transport saw %d requests, the last for %q; want the sandbox's one", rt.hits, rt.url)
	}
	now := `import "boru:time-util" convert String (TimeUtil.now)`
	for name, src := range map[string]string{"a sandbox": inSandbox(now), "a sandbox inside a sandbox": inSandbox(inSandbox(now))} {
		res, err := a.RunInterp(src)
		if err != nil || len(res) != 1 || fmt.Sprint(res[0]) != "2021-01-01T00:00:00Z" {
			t.Errorf("%s: the clock reads %v, %v, want the host's 2021-01-01T00:00:00Z", name, res, err)
		}
	}
}

// A sandbox writes where its caller writes, and reads its caller's input
// through the caller's one reader: a line read in a sandbox is the next
// line, and the caller's next read is the one after.
func TestSandboxWritesAndReadsWhereItsCallerDoes(t *testing.T) {
	a, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	a.SetOutput(&out)
	a.NativeRegistry().Input = strings.NewReader("one\ntwo\nthree\n")

	res, err := a.RunInterp(`import "boru:io" import "boru:vm"
		IO.read-line (IO.stdin)
		Vm.run "import \"boru:io\" print \"from the sandbox\" IO.read-line (IO.stdin)"
		IO.read-line (IO.stdin)`)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(res); got != "[one two three]" {
		t.Errorf("the lines read are %s, want the sandbox to read the second", got)
	}
	if out.String() != "from the sandbox\n" {
		t.Errorf("the program's output holds %q, want the sandbox's line", out.String())
	}
}

// A program that has switched itself to an in-memory file system
// (`__sys.fs`) runs its sandboxes in it: a sandbox's write is the
// program's to read back, and nothing reaches the disk.
func TestSandboxRunsInTheProgramsInMemoryFileSystem(t *testing.T) {
	a, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	onDisk := filepath.ToSlash(t.TempDir()) + "/written.txt" // spliced into boru source, where `\` escapes
	res, err := a.RunInterp(`import "boru:io"
		context.__sys.fs set mem true
		` + inSandbox(`import "boru:io" IO.write (make Pathon "`+onDisk+`") "by the sandbox"`) + `
		drop
		convert String (IO.read (make Pathon "` + onDisk + `"))`)
	if err != nil || len(res) != 1 || fmt.Sprint(res[0]) != "by the sandbox" {
		t.Errorf("the program read back %v, %v, want the sandbox's write", res, err)
	}
	if _, err := os.Stat(onDisk); err == nil {
		t.Errorf("the sandbox wrote %s on the disk, past the program's in-memory file system", onDisk)
	}
}
