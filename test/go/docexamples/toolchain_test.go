// toolchain_test.go pins the modules' minimum Go to ONE version.
//
// go.work and the go.mod of every module it lists state the same `go`
// directive, and none carries a `toolchain` line. Two things rest on that:
//
//   - CI reads the minimum from a single file (scripts/go-version.sh reads
//     lang/go/go.mod) and builds every module with what it finds there;
//   - a module requires its siblings, so one left on an older directive
//     publishes a minimum that its own requirements refuse to build with.
//
// A `toolchain` line is refused because it is a second, quieter place for a
// version to live: it changes what a developer's go command downloads and
// says nothing to a consumer, who gets the `go` directive alone.
package docexamples

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	goDirectiveRe = regexp.MustCompile(`(?m)^go[ \t]+(\S+)[ \t]*$`)
	toolchainRe   = regexp.MustCompile(`(?m)^toolchain[ \t]+\S+`)
	// A full release version, patch included: `go 1.27` would leave the
	// patch to whoever reads it, and actions/setup-go reads it one way and
	// the go command another.
	goReleaseRe = regexp.MustCompile(`^1\.\d+\.\d+$`)
)

// workspaceModules returns the directories go.work lists, as written there.
func workspaceModules(t *testing.T, goWork string) []string {
	t.Helper()
	var dirs []string
	inUse := false
	for _, line := range strings.Split(goWork, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, "//"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		switch {
		case line == "use (":
			inUse = true
		case inUse && line == ")":
			inUse = false
		case inUse && line != "":
			dirs = append(dirs, line)
		case strings.HasPrefix(line, "use "):
			dirs = append(dirs, strings.TrimSpace(strings.TrimPrefix(line, "use ")))
		}
	}
	return dirs
}

func TestOneGoDirective(t *testing.T) {
	root := docRoot()
	workBytes, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		t.Fatalf("reading go.work: %v", err)
	}
	work := string(workBytes)

	m := goDirectiveRe.FindStringSubmatch(work)
	if m == nil {
		t.Fatalf("go.work has no go directive")
	}
	floor := m[1]
	if !goReleaseRe.MatchString(floor) {
		t.Errorf("go.work says `go %s`: the directive names a full release, patch included (1.27.0, not 1.27)", floor)
	}
	if toolchainRe.MatchString(work) {
		t.Errorf("go.work carries a toolchain line: the go directive is the one place the version lives")
	}

	dirs := workspaceModules(t, work)
	if len(dirs) == 0 {
		t.Fatalf("go.work lists no module: the parse of its use block found nothing")
	}
	for _, dir := range dirs {
		modPath := filepath.Join(root, dir, "go.mod")
		modBytes, err := os.ReadFile(modPath)
		if err != nil {
			t.Errorf("go.work lists %s, and its go.mod does not read: %v", dir, err)
			continue
		}
		mod := string(modBytes)
		got := goDirectiveRe.FindStringSubmatch(mod)
		switch {
		case got == nil:
			t.Errorf("%s/go.mod has no go directive", dir)
		case got[1] != floor:
			t.Errorf("%s/go.mod says `go %s`, go.work says `go %s`: one minimum for every module", dir, got[1], floor)
		}
		if toolchainRe.MatchString(mod) {
			t.Errorf("%s/go.mod carries a toolchain line: the go directive is the one place the version lives", dir)
		}
	}
}

// TestWorkspaceModulesParse pins the go.work reader on both spellings of a
// use directive, so the gate above cannot pass by finding no module.
func TestWorkspaceModulesParse(t *testing.T) {
	got := workspaceModules(t, "go 1.27.0\n\nuse ./solo // one line\n\nuse (\n\t./core/go\n\t./lang/go // trailing\n\n)\n")
	want := []string{"./solo", "./core/go", "./lang/go"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("workspaceModules = %q, want %q", got, want)
	}
}
