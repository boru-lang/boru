// fetchpinned_test.go runs scripts/fetch-pinned.sh — how CI fetches what
// it runs from another project's release — against a list and a host of
// the test's own, and reads the repository's list against what CI asks
// of it.
//
// On an ordinary day the script fetches a file and the checksum matches.
// Every other day — no line for the URL, a host that is down, a file that
// is not the one that was listed — would otherwise first run when it
// happens; here each is made.
package docexamples

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

// sumOf is the sha256 of content, as the list writes it.
func sumOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// pinnedScripts is a directory holding a copy of scripts/fetch-pinned.sh,
// of the heartbeat it runs its fetch under, and of each other script
// named, beside a checksum list of the test's own: the script reads the
// list that is beside it.
func pinnedScripts(t *testing.T, list string, others ...string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"pinned-checksums.txt": "# a test's list\n" + list}
	for _, name := range append([]string{"fetch-pinned.sh", "with-heartbeat.sh"}, others...) {
		script, err := os.ReadFile(filepath.Join(docRoot(), "scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(script)
	}
	writeTree(t, dir, files)
	return dir
}

// fetchPinned runs the copy of the script in scripts for url into file,
// trying a failed fetch again as often as retries says.
func fetchPinned(t *testing.T, scripts, url, file, retries string) scriptRun {
	t.Helper()
	needTools(t, "fetch-pinned.sh", "curl", "awk")
	return runScriptAt(t, filepath.Join(scripts, "fetch-pinned.sh"),
		[]string{"PINNED_FETCH_RETRIES=" + retries, "NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1"}, url, file)
}

// served is a directory with one file in it, and the file's URL.
func served(t *testing.T, name, content string) (url string) {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{name: content})
	return "file://" + filepath.ToSlash(filepath.Join(dir, name))
}

func TestFetchPinnedKeepsTheFilePinned(t *testing.T) {
	url := served(t, "tool.tar.gz", "the tool\n")
	scripts := pinnedScripts(t, sumOf("another file\n")+"  "+url+".sig\n"+sumOf("the tool\n")+"  "+url+"\n")
	file := filepath.Join(t.TempDir(), "fetched.tar.gz")

	run := fetchPinned(t, scripts, url, file, "0")
	if run.exit != 0 || run.stderr != "" || run.stdout != "==> fetch-pinned: fetched.tar.gz is the file pinned for "+url+"\n" {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if got, _ := os.ReadFile(file); string(got) != "the tool\n" {
		t.Errorf("the file kept holds %q", got)
	}
	if left, _ := filepath.Glob(file + ".*"); len(left) != 0 {
		t.Errorf("left beside the file: %v", left)
	}
}

// Each refusal is exit 1 with its reason, and leaves the file as it was —
// here, the one a run before left.
func TestFetchPinnedRefuses(t *testing.T) {
	url := served(t, "tool.tar.gz", "the tool\n")
	for _, tc := range []struct {
		name, list, url string
		says            []string
	}{
		{"a URL the list does not hold", sumOf("the tool\n") + "  " + url + ".sig\n", url,
			[]string{"fetch-pinned: no checksum for " + url + " in scripts/pinned-checksums.txt: not fetched\n"}},
		{"a URL the list holds a longer one of", sumOf("the tool\n") + "  " + url + "\n", strings.TrimSuffix(url, ".gz"),
			[]string{"fetch-pinned: no checksum for " + strings.TrimSuffix(url, ".gz") + " in scripts/pinned-checksums.txt: not fetched\n"}},
		{"a list with no lines", "", url,
			[]string{"fetch-pinned: no checksum for " + url + " in scripts/pinned-checksums.txt: not fetched\n"}},
		{"a URL the list names twice", sumOf("the tool\n") + "  " + url + "\n" + sumOf("another\n") + "  " + url + "\n", url,
			[]string{"fetch-pinned: scripts/pinned-checksums.txt names " + url + " more than once: not fetched\n"}},
		{"a file that is not the one listed", sumOf("the tool, as it was\n") + "  " + url + "\n", url,
			[]string{"fetch-pinned: what " + url + " serves is not the file this repository pinned: not kept\n",
				"    sha256 " + sumOf("the tool\n") + "\n", "    pinned " + sumOf("the tool, as it was\n") + "\n"}},
		{"a URL nothing is served at", sumOf("the tool\n") + "  " + url + ".old\n", url + ".old",
			[]string{"fetch-pinned: could not be fetched: " + url + ".old\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "fetched.tar.gz")
			writeTree(t, filepath.Dir(file), map[string]string{"fetched.tar.gz": "from a run before\n"})
			run := fetchPinned(t, pinnedScripts(t, tc.list), tc.url, file, "0")
			if run.exit != 1 || run.stdout != "" {
				t.Errorf("exit %d, want 1 and nothing on stdout\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
			}
			for _, says := range tc.says {
				if !strings.Contains(run.stderr, says) {
					t.Errorf("stderr lacks %q\n%s", says, quoted(run.stderr))
				}
			}
			if got, _ := os.ReadFile(file); string(got) != "from a run before\n" {
				t.Errorf("the file now holds %q", got)
			}
			if left, _ := filepath.Glob(file + ".*"); len(left) != 0 {
				t.Errorf("left beside the file: %v", left)
			}
		})
	}
}

// flakyHost serves "the tool\n" at /tool — after answering 503 as often
// as busy says — and sends /moved there. It counts what it is asked.
func flakyHost(t *testing.T, busy int32) (url string, asked *atomic.Int32) {
	t.Helper()
	asked = new(atomic.Int32)
	mux := http.NewServeMux()
	mux.HandleFunc("/tool", func(w http.ResponseWriter, _ *http.Request) {
		if asked.Add(1) <= busy {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("the tool\n"))
	})
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/tool", http.StatusFound)
	})
	host := httptest.NewServer(mux)
	t.Cleanup(host.Close)
	return host.URL, asked
}

// A host that is busy is asked again; one that stays busy fails the fetch
// once the retries are spent. And a file that has moved is followed: a
// release's archive is served from another host than its URL names.
func TestFetchPinnedAsksABusyHostAgain(t *testing.T) {
	list := func(url string) string { return sumOf("the tool\n") + "  " + url + "\n" }

	host, asked := flakyHost(t, 1)
	file := filepath.Join(t.TempDir(), "tool")
	run := fetchPinned(t, pinnedScripts(t, list(host+"/tool")), host+"/tool", file, "2")
	if got, _ := os.ReadFile(file); run.exit != 0 || string(got) != "the tool\n" || asked.Load() != 2 {
		t.Errorf("busy once: exit %d, asked %d times, the file holds %q\n%s", run.exit, asked.Load(), got, quoted(run.stderr))
	}

	host, asked = flakyHost(t, 1)
	file = filepath.Join(t.TempDir(), "tool")
	run = fetchPinned(t, pinnedScripts(t, list(host+"/tool")), host+"/tool", file, "0")
	if _, err := os.Stat(file); run.exit != 1 || err == nil || asked.Load() != 1 ||
		!strings.Contains(run.stderr, "fetch-pinned: could not be fetched: "+host+"/tool\n") {
		t.Errorf("busy, and no retry allowed: exit %d, asked %d times\n%s", run.exit, asked.Load(), quoted(run.stderr))
	}

	host, _ = flakyHost(t, 0)
	file = filepath.Join(t.TempDir(), "tool")
	run = fetchPinned(t, pinnedScripts(t, list(host+"/moved")), host+"/moved", file, "0")
	if got, _ := os.ReadFile(file); run.exit != 0 || string(got) != "the tool\n" {
		t.Errorf("moved: exit %d, the file holds %q\n%s", run.exit, got, quoted(run.stderr))
	}
}

// Between two tries of a busy host curl says nothing, and the waits double
// to a minute: the fetch runs under the heartbeat, which says that it
// still runs (AGENTS.md, "Transient tasks report progress"). A host busy
// twice is asked a third time three seconds in.
func TestFetchPinnedSaysTheFetchStillRuns(t *testing.T) {
	host, asked := flakyHost(t, 2)
	file := filepath.Join(t.TempDir(), "tool")
	scripts := pinnedScripts(t, sumOf("the tool\n")+"  "+host+"/tool\n")
	needTools(t, "fetch-pinned.sh", "curl", "awk")
	run := runScriptAt(t, filepath.Join(scripts, "fetch-pinned.sh"),
		[]string{"PINNED_FETCH_RETRIES=2", "HEARTBEAT=1", "NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1"}, host+"/tool", file)
	if got, _ := os.ReadFile(file); run.exit != 0 || string(got) != "the tool\n" || asked.Load() != 3 {
		t.Fatalf("busy twice: exit %d, asked %d times, the file holds %q\n%s", run.exit, asked.Load(), got, quoted(run.stderr))
	}
	if !regexp.MustCompile(`(?m)^==> fetch-pinned: fetching tool: still running, [0-9]+s elapsed$`).MatchString(run.stderr) {
		t.Errorf("three seconds of waiting, and no line that says the fetch still runs:\n%s", quoted(run.stderr))
	}
}

// With no list beside it the script fetches nothing.
func TestFetchPinnedNeedsItsList(t *testing.T) {
	url := served(t, "tool.tar.gz", "the tool\n")
	scripts := pinnedScripts(t, sumOf("the tool\n")+"  "+url+"\n")
	if err := os.Remove(filepath.Join(scripts, "pinned-checksums.txt")); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "fetched.tar.gz")
	run := fetchPinned(t, scripts, url, file, "0")
	if _, err := os.Stat(file); run.exit != 1 || run.stdout != "" || err == nil || !strings.Contains(run.stderr, "pinned-checksums.txt") {
		t.Errorf("exit %d, want 1 and nothing fetched\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
}

func TestFetchPinnedUsage(t *testing.T) {
	scripts := pinnedScripts(t, "")
	for _, args := range [][]string{nil, {"https://example.com/x"}, {"https://example.com/x", "a", "b"}} {
		run := runScriptAt(t, filepath.Join(scripts, "fetch-pinned.sh"), nil, args...)
		if run.exit != 2 || !strings.Contains(run.stderr, "usage: scripts/fetch-pinned.sh URL FILE") {
			t.Errorf("%v: exit %d, want 2 and the usage\n%s", args, run.exit, quoted(run.stderr))
		}
	}
}

// ciFiles is the text of every workflow, action and script CI runs, by
// path from the repository's root.
func ciFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, pattern := range []string{".github/workflows/*.yml", ".github/actions/*/action.yml", "scripts/*.sh"} {
		paths, err := filepath.Glob(filepath.Join(docRoot(), filepath.FromSlash(pattern)))
		if err != nil || len(paths) == 0 {
			t.Fatalf("%s: no files (%v)", pattern, err)
		}
		for _, path := range paths {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(docRoot(), path)
			files[filepath.ToSlash(rel)] = string(data)
		}
	}
	return files
}

// pinnedList is the repository's list: URL → sha256.
func pinnedList(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(docRoot(), "scripts", "pinned-checksums.txt"))
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`^([0-9a-f]{64})  (https://\S+)$`)
	list := map[string]string{}
	for i, text := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if strings.HasPrefix(text, "#") {
			continue
		}
		m := line.FindStringSubmatch(text)
		if m == nil {
			t.Errorf("scripts/pinned-checksums.txt:%d is neither a comment nor `<sha256>  <https URL>`: %q", i+1, text)
			continue
		}
		if _, twice := list[m[2]]; twice {
			t.Errorf("scripts/pinned-checksums.txt:%d names %s again", i+1, m[2])
		}
		list[m[2]] = m[1]
	}
	return list
}

// This repository: what CI fetches from a release has its line in the
// list. For the lint tool that is the archive of the version the setup
// action installs, for each system the script knows — without the line the
// tool is still installed, built from source for a minute and more on
// every cold cache, and nothing else would say that the pin was forgotten
// when the version was raised. For any other file it is the URL as a
// workflow writes it — without the line the fetch is refused.
func TestWhatCIFetchesIsPinned(t *testing.T) {
	list := pinnedList(t)
	files := ciFiles(t)

	m := regexp.MustCompile(`(?s)\n  lint-version:\n.*?\n    default: '(v[0-9.]+)'`).FindStringSubmatch(files[".github/actions/setup/action.yml"])
	if m == nil {
		t.Fatal("the setup action has no lint-version default")
	}
	version := m[1]
	for _, system := range []string{"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"} {
		url := "https://github.com/golangci/golangci-lint/releases/download/" + version +
			"/golangci-lint-" + strings.TrimPrefix(version, "v") + "-" + system + ".tar.gz"
		if list[url] == "" {
			t.Errorf("scripts/pinned-checksums.txt has no line for %s", url)
		}
	}
	// The commit gate tells a developer how to get the same version.
	if !strings.Contains(files["scripts/commit-gate.sh"], "golangci-lint@"+version) {
		t.Errorf("scripts/commit-gate.sh does not name %s where it says how to install the tool", version)
	}

	written := 0
	release := regexp.MustCompile(`https://github\.com/[\w.-]+/[\w.-]+/releases/download/[^\s"'$]+`)
	for path, text := range files {
		if !strings.HasPrefix(path, ".github/") {
			continue
		}
		for _, url := range release.FindAllString(text, -1) {
			written++
			if list[url] == "" {
				t.Errorf("%s fetches %s, which scripts/pinned-checksums.txt has no line for", path, url)
			}
		}
	}
	if written == 0 {
		t.Error("no workflow names a release's file: the spec job's elan archive was one")
	}
}

// And nothing CI runs fetches a file another way. A fetch outside the
// pinned one is how a job comes to run whatever a host serves that day —
// and to fail when the host has a bad minute.
func TestCIFetchesOnlyThroughThePinnedFetch(t *testing.T) {
	fetch := regexp.MustCompile(`(^|[^\w.-])(curl|wget)(\s|$)`)
	for path, text := range ciFiles(t) {
		if path == "scripts/fetch-pinned.sh" {
			if !fetch.MatchString(text) {
				t.Error("scripts/fetch-pinned.sh fetches with neither curl nor wget: this test reads for those two")
			}
			continue
		}
		for i, line := range strings.Split(text, "\n") {
			if code := strings.TrimSpace(line); !strings.HasPrefix(code, "#") && fetch.MatchString(code) {
				t.Errorf("%s:%d fetches for itself; scripts/fetch-pinned.sh is how CI fetches a file:\n    %s", path, i+1, code)
			}
		}
	}
}
