// public_test.go holds the release check to its fourth part: the public
// proxy and the checksum database, asked for every module of a release.
//
// Neither can be asked from a test. A release that is on this machine is
// nobody else's to fetch, and each of the two keeps for good what it is
// first given for a version. So both are stood in for, by one server on
// this machine. It gives out a module cache's downloads, which is all a
// proxy is to the go command, and beneath them a checksum database — the
// one golang.org/x/mod has for its own tests, signing with a key made for
// the run — which reads a version from that proxy when it is first asked
// for it and keeps what it read, as the real one does.
//
// And no test of a release reaches a network at all: every rig names a
// listener of its own as the proxy of every request that leaves the
// machine, which refuses what it is asked and fails the test that asked.
package release

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb"
	"golang.org/x/mod/sumdb/dirhash"
	"golang.org/x/mod/sumdb/note"
)

// tripwire is where a command ends up that reaches for a network: a
// listener on this machine, named as the proxy of every request that
// leaves it. It gives nothing, and keeps what it was asked.
type tripwire struct {
	url string

	mu      sync.Mutex
	reached []string
}

func newTripwire(t *testing.T) *tripwire {
	t.Helper()
	w := &tripwire{}
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		w.mu.Lock()
		w.reached = append(w.reached, req.Method+" "+req.RequestURI)
		w.mu.Unlock()
		http.Error(rw, "the tests of a release reach no network", http.StatusBadGateway)
	}))
	t.Cleanup(server.Close)
	w.url = server.URL
	return w
}

// env names the tripwire to whatever reads a proxy from its environment
// — the go command, and git with curl beneath it — in both spellings, and
// lets no host past it. (A server on this machine is asked directly all
// the same: nothing sends a request for 127.0.0.1 to a proxy.)
func (w *tripwire) env() []string {
	return []string{
		"HTTP_PROXY=" + w.url, "HTTPS_PROXY=" + w.url, "ALL_PROXY=" + w.url, "NO_PROXY=",
		"http_proxy=" + w.url, "https_proxy=" + w.url, "all_proxy=" + w.url, "no_proxy=",
	}
}

// taken is what reached the tripwire since it was last asked.
func (w *tripwire) taken() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	reached := w.reached
	w.reached = nil
	return reached
}

// A command of a rig that reaches for another machine reaches the rig's
// tripwire, which connects it to nothing: here the go command, told of a
// proxy that is on no machine.
func TestReleaseTestsReachNoNetwork(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	cmd := exec.Command("go", "mod", "download", "-json", "example.test/nowhere@v1.0.0")
	cmd.Dir = r.dir
	cmd.Env = append(append([]string{}, r.env...), "GOPROXY=https://proxy.example.test", "GOWORK=off", "GOFLAGS=-modcacherw")
	out, err := cmd.CombinedOutput()
	reached := r.wire.taken()
	if err == nil || len(reached) == 0 {
		t.Fatalf("the go command ended with %v, and reached the tripwire %d times\n%s", err, len(reached), out)
	}
	for _, what := range reached {
		if what != "CONNECT proxy.example.test:443" {
			t.Errorf("the tripwire was asked %q: want only to connect to the proxy named", what)
		}
	}
}

// A go command of a rig starts nothing that outlives it. Under a user
// with no telemetry of the day the go command takes the day's token and
// starts a child that goes on after it, writing under that user's
// settings; a rig's user is new, and its settings are in the directory
// the test removes as it ends (quietGo). So the rig's go command says
// its telemetry is off and kept inside the rig — not off for the machine
// that runs the test, even one that names a directory for its user's
// settings — and a go command leaves there the setting alone: no token,
// and no count.
func TestReleaseRigGoStartsNothingThatOutlivesIt(t *testing.T) {
	// A machine that names where its user's settings are: the rig's are
	// still its own. (Not in parallel: the name is the process's.)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	r := newReleaseRig(t)
	goIn := func(args ...string) (string, error) {
		cmd := exec.Command("go", args...)
		cmd.Dir = r.dir
		cmd.Env = append(append([]string{}, r.env...), "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := goIn("env", "GOTELEMETRY", "GOTELEMETRYDIR")
	if err != nil {
		t.Fatalf("go env: %v\n%s", err, out)
	}
	said := strings.Split(strings.TrimSpace(out), "\n")
	if len(said) != 2 || said[0] != "off" {
		t.Fatalf("the rig's go command says of its telemetry\n%s\nwant off, and where it is kept", quoted(out))
	}
	kept := said[1]
	if rel, err := filepath.Rel(r.dir, kept); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("the rig's go command keeps its telemetry in %s, which is not in the rig (%s): the rig changed a setting of the machine's", kept, r.dir)
	}
	// A go command that works as the rig's do: it reads the module graph,
	// and fails where the proxy is off.
	if out, err := goIn("mod", "download", "-json", "example.test/nowhere@v1.0.0"); err == nil {
		t.Fatalf("a module that is nowhere was downloaded\n%s", out)
	}
	entries, err := os.ReadDir(kept)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if strings.Join(names, " ") != "mode" {
		t.Errorf("after a go command, the rig's telemetry directory holds %q: want the setting (mode) alone — a token or a count is a go command that started its child", names)
	}
}

// publicRoutes stands in for the public proxy and the checksum database.
type publicRoutes struct {
	rig   *releaseRig
	store string       // the proxy's module cache: what it has fetched, and keeps
	url   string       // where the proxy is
	name  string       // the database's name
	key   string       // the database as GOSUMDB names it: the key it signs with, to verify by
	db    http.Handler // the database: it keeps what it once read

	mu      sync.Mutex
	asked   []string       // every path asked of the two, in order
	late    map[string]int // by module: askings the proxy still answers "no such version"
	unknown map[string]int // by module: readings the database still fails
}

func newPublicRoutes(t *testing.T, r *releaseRig) *publicRoutes {
	t.Helper()
	const name = "sum.made-up.test"
	signer, verifier, err := note.GenerateKey(rand.Reader, name)
	if err != nil {
		t.Fatal(err)
	}
	p := &publicRoutes{
		rig: r, store: filepath.Join(r.dir, "proxy"), name: name, key: verifier,
		late: map[string]int{}, unknown: map[string]int{},
	}
	p.db = sumdb.NewServer(sumdb.NewTestServer(signer, p.read))
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	p.url = server.URL
	return p
}

// ServeHTTP is the proxy, and under /sumdb/<name>/ the database: a proxy
// that says it carries a database is asked for all of it, as the public
// one is.
func (p *publicRoutes) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	at := req.URL.Path
	late := false
	p.mu.Lock()
	p.asked = append(p.asked, at)
	of, file, found := strings.Cut(strings.TrimPrefix(at, "/"+releasePath+"/"), "/@v/")
	version, info := strings.CutSuffix(file, ".info")
	if found && info && p.late[of] > 0 {
		p.late[of]--
		late = true
	}
	p.mu.Unlock()
	beneath := "/sumdb/" + p.name
	switch {
	case late:
		// As the public proxy says it, of a tag it does not find.
		http.Error(w, "not found: "+releasePath+"/"+of+"@"+version+": invalid version: unknown revision "+of+"/"+version, http.StatusNotFound)
	case at == beneath+"/supported":
	case strings.HasPrefix(at, beneath+"/"):
		http.StripPrefix(beneath, p.db).ServeHTTP(w, req)
	default:
		http.FileServer(http.Dir(filepath.Join(p.store, "cache", "download"))).ServeHTTP(w, req)
	}
}

// read is the database reading a version it is asked for and does not
// have: from the proxy, whose files it hashes as the go command does. The
// server over it keeps the answer, and never reads a version twice.
func (p *publicRoutes) read(path, version string) ([]byte, error) {
	of := strings.TrimPrefix(path, releasePath+"/")
	p.mu.Lock()
	unknown := p.unknown[of] > 0
	if unknown {
		p.unknown[of]--
	}
	p.mu.Unlock()
	if unknown {
		return nil, fs.ErrNotExist
	}
	escaped, err := module.EscapePath(path)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(p.store, "cache", "download", filepath.FromSlash(escaped), "@v", version)
	sum, err := dirhash.HashZip(file+".zip", dirhash.Hash1)
	if err != nil {
		return nil, err
	}
	modsum, err := dirhash.Hash1([]string{"go.mod"}, func(string) (io.ReadCloser, error) { return os.Open(file + ".mod") })
	if err != nil {
		return nil, err
	}
	return []byte(path + " " + version + " " + sum + "\n" + path + " " + version + "/go.mod " + modsum + "\n"), nil
}

// fetch is the proxy's own fetch of versions, from where the repository
// is: what it does when a version is first asked for. What it has of a
// version it keeps, whatever the tag names later.
func (p *publicRoutes) fetch(t *testing.T, versions ...string) {
	t.Helper()
	for _, version := range versions {
		p.rig.fetched(t, p.store, version)
	}
}

// forget is the proxy letting go of all it has: it promises to keep
// nothing for ever. The database keeps what it read.
func (p *publicRoutes) forget(t *testing.T) {
	t.Helper()
	if err := os.RemoveAll(p.store); err != nil {
		t.Fatal(err)
	}
}

// env asks the check for the public routes, and names these two as them.
func (p *publicRoutes) env(more ...string) []string {
	return append([]string{"RELEASE_PUBLIC=1", "RELEASE_PUBLIC_PROXY=" + p.url, "RELEASE_PUBLIC_SUMDB=" + p.key}, more...)
}

// gives is the last thing a check says that the two passed.
func (p *publicRoutes) gives() string {
	return "release-verify: the public proxy (" + p.url + ") and the checksum database (" + p.name +
		") give all 3 modules as their tags hold them\n"
}

// notYet is what the check says of modules the two did not give, before
// it waits to ask again: with why, the go command's first line on the
// first of them.
func notYet(modules, seconds, why string) string {
	return "release-verify: the public proxy or the checksum database does not give " + modules + " yet — asking again in " + seconds +
		" s. The go command: " + why + "\n"
}

// notThere is the go command's first line on a module the proxy does not
// have.
func (p *publicRoutes) notThere(of string) string {
	return releasePath + "/" + of + "@v0.0.1: reading " + p.url + p.askedFor(of)[0] + ": 404 Not Found"
}

// gaveUp is what the check says when its time is over, of the modules
// the two did not give.
func gaveUp(proxy, database, modules, seconds string) string {
	return "release-verify: the public proxy (" + proxy + ") or the checksum database (" + database + ") did not give " + modules +
		" within " + seconds + " s. The release is pushed and stands. Both fetch a version when it is asked for, " +
		"and the proxy keeps a 'no such version' for up to half an hour: ask again later, with RELEASE_PUBLIC=1 scripts/release-verify.sh v0.0.1\n"
}

// taken is every path asked of the two since they were last asked, a
// line each.
func (p *publicRoutes) taken() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	asked := strings.Join(p.asked, "\n")
	p.asked = nil
	return asked
}

// askedFor is the requests one asking of the two for a module makes: the
// proxy for what the version is and for its go.mod, the database for the
// two hashes, and the proxy for the files.
func (p *publicRoutes) askedFor(of string) []string {
	at := "/" + releasePath + "/" + of + "/@v/v0.0.1"
	return []string{at + ".info", at + ".mod", "/sumdb/" + p.name + "/lookup/" + releasePath + "/" + of + "@v0.0.1", at + ".zip"}
}

// fetched reads a version of one of the hub's modules ("core/go@v0.0.1")
// as the go command does from the repository itself, into a module cache,
// and says what it is by the go command's two hashes: of its files, and of
// its go.mod.
func (r *releaseRig) fetched(t *testing.T, modcache, version string) string {
	t.Helper()
	cmd := exec.Command("go", "mod", "download", "-json", releasePath+"/"+version)
	cmd.Dir = r.dir
	cmd.Env = append(append([]string{}, r.env...), "GOMODCACHE="+modcache, "GOFLAGS=-modcacherw", "GOWORK=off", "GOPRIVATE="+releasePath)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var got struct{ Sum, GoModSum string }
	if err == nil {
		err = json.Unmarshal(out, &got)
	}
	if err != nil || got.Sum == "" || got.GoModSum == "" {
		t.Fatalf("fetching %s from the hub: %v\n%s\n%s", version, err, out, stderr.String())
	}
	return got.Sum + " " + got.GoModSum
}

// heldClock is a run's clock in the test's hands: `sleep` is over at
// once, and `date +%s` is the seconds slept so far. A wait of half an
// hour takes no time, and ends on the second it should.
type heldClock struct{ file string }

func (r *releaseRig) holdClock(t *testing.T) heldClock {
	t.Helper()
	clock := heldClock{filepath.Join(r.dir, "slept")}
	clock.slept(t)
	r.standIn(t, "sleep", "held-clock", "echo \"$1\" >> '"+clock.file+"'\nexit 0")
	r.standIn(t, "date", "held-clock", "if [ \"$1\" = +%s ]; then\n  now=1800000000\n"+
		"  while read -r seconds; do now=$((now + seconds)); done < '"+clock.file+"'\n  echo \"$now\"\n  exit 0\nfi")
	return clock
}

// slept is every sleep since it was last asked, a line each — and the
// clock starts again.
func (c heldClock) slept(t *testing.T) string {
	t.Helper()
	slept, err := os.ReadFile(c.file)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return string(slept)
}

// released makes the first release of a rig's repository, every module at
// v0.0.1, and returns the versions.
func (r *releaseRig) released(t *testing.T) []string {
	t.Helper()
	if run := r.run(t, "release.sh", nil); run.exit != 0 {
		t.Fatalf("the release: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	return []string{"core/go@v0.0.1", "lang/go@v0.0.1", "cmd/go@v0.0.1"}
}

// verifyFromOrigin runs the check as it runs after a release: of what the
// remote has, from the checkout — with a workspace named, this checkout's,
// which the check's own steps leave aside.
func (r *releaseRig) verifyFromOrigin(t *testing.T, env ...string) scriptRun {
	t.Helper()
	return r.run(t, "release-verify.sh", append([]string{"GOWORK=" + filepath.Join(r.checkout, "go.work")}, env...))
}

// Asked for, the public proxy and the checksum database are asked for
// every module of the release, each once — whatever the machine's owner
// has told the go command of this repository — and what they give is what
// the tags hold.
func TestReleaseVerifyAsksThePublicRoutes(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	public := newPublicRoutes(t, r)
	clock := r.holdClock(t)

	// What is asked for is read before anything else is: there is no
	// release here yet, and the check has not looked for one.
	for _, tc := range []struct {
		name string
		env  []string
		says string
	}{
		{"of a repository on this machine", []string{"RELEASE_PUBLIC=1", "RELEASE_REPO=../hub/boru"},
			"RELEASE_PUBLIC asks the public proxy for a release that is on GitHub: the one in ../hub/boru is on this machine, and nobody else can fetch it"},
		{"neither asked for nor not", []string{"RELEASE_PUBLIC=yes"}, "RELEASE_PUBLIC is 1 or 0, not 'yes'"},
		{"a time that is no number", public.env("RELEASE_PUBLIC_WAIT=soon"),
			"RELEASE_PUBLIC_WAIT and RELEASE_PUBLIC_EVERY are whole numbers of seconds, not 'soon'"},
		{"a pause that is less than none", public.env("RELEASE_PUBLIC_EVERY=-1"),
			"RELEASE_PUBLIC_WAIT and RELEASE_PUBLIC_EVERY are whole numbers of seconds, not '-1'"},
		// One proxy, and a database: with a second source, or with none
		// that holds the first to what it gave, the check could pass on
		// what neither has.
		{"a proxy and then the repository", public.env("RELEASE_PUBLIC_PROXY=" + public.url + ",direct"),
			"RELEASE_PUBLIC_PROXY is one proxy, not the list '" + public.url + ",direct': what the first does not have, the go command would get from the next"},
		{"a proxy or else another", public.env("RELEASE_PUBLIC_PROXY=" + public.url + "|https://proxy.example.test"),
			"RELEASE_PUBLIC_PROXY is one proxy, not the list '" + public.url + "|https://proxy.example.test': what the first does not have, the go command would get from the next"},
		{"the repository for a proxy", public.env("RELEASE_PUBLIC_PROXY=direct"), "RELEASE_PUBLIC_PROXY is the URL of a proxy, not 'direct'"},
		{"a proxy with no host", public.env("RELEASE_PUBLIC_PROXY=https://"), "RELEASE_PUBLIC_PROXY is the URL of a proxy, not 'https://'"},
		{"no database", public.env("RELEASE_PUBLIC_SUMDB=off"), "RELEASE_PUBLIC_SUMDB names the checksum database to ask, and 'off' is none"},
	} {
		run := r.verifyFromOrigin(t, tc.env...)
		if want := "release-verify: " + tc.says + "\n"; run.exit != 1 || run.stderr != want || run.stdout != "" {
			t.Errorf("%s: exit %d\n%s\n%s\nwant\n%s", tc.name, run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
		}
	}

	versions := r.released(t)
	public.fetch(t, versions...)

	// Not asked for, they are not asked: the check is the three it was.
	run := r.verifyFromOrigin(t, append(public.env(), "RELEASE_PUBLIC=0")...)
	if run.exit != 0 || run.stdout != releaseVerified || run.stderr != "" {
		t.Errorf("not asked for: exit %d\n%s\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(releaseVerified))
	}
	if asked := public.taken(); asked != "" {
		t.Errorf("not asked for, the check asked the two for\n%s", asked)
	}

	// Asked for, with neither of the two named, they are the go command's
	// own: the public proxy, which in a test is the tripwire. The check
	// reaches for it for every module, is connected to nothing, and says
	// which two it asked.
	run = r.verifyFromOrigin(t, "RELEASE_PUBLIC=1", "RELEASE_PUBLIC_WAIT=0")
	reached := r.wire.taken()
	if want := gaveUp("https://proxy.golang.org", "sum.golang.org", "core/go v0.0.1, lang/go v0.0.1, cmd/go v0.0.1", "0"); run.exit != 1 ||
		run.stdout != releaseVerified || !strings.HasSuffix(run.stderr, "\n"+want) || len(reached) < 3 {
		t.Errorf("with neither named: exit %d, and the tripwire was reached %d times\n%s\n%s\nwant it to end\n%s",
			run.exit, len(reached), quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	for _, what := range reached {
		if what != "CONNECT proxy.golang.org:443" {
			t.Errorf("with neither named, the check reached for %q: want the public proxy alone", what)
		}
	}
	if asked := public.taken(); asked != "" {
		t.Errorf("with neither named, the check asked the test's two for\n%s", asked)
	}

	// Asked for — on a machine whose owner has told the go command, in its
	// environment and for good (`go env -w`), that this repository is
	// private: fetched from GitHub itself, and not held to the database.
	// The check asks as somebody who has said nothing.
	owners := filepath.Join(r.dir, "go-env")
	private := "github.com/made_up"
	writeTree(t, r.dir, map[string]string{"go-env": "GOPRIVATE=" + private + "\nGOPROXY=off\nGOSUMDB=off\n"})
	run = r.verifyFromOrigin(t, public.env("GOENV="+owners, "GOPRIVATE="+private, "GONOPROXY="+private, "GONOSUMDB="+private)...)
	if want := releaseVerified + public.gives(); run.exit != 0 || run.stdout != want || run.stderr != "" {
		t.Errorf("asked for: exit %d\n%s\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	// Each module is asked for once, of both, in the order the release
	// lists them — though the check has fetched every one of them already,
	// from the repository: what it asks the two for comes from the two.
	var want []string
	for _, of := range []string{"core/go", "lang/go", "cmd/go"} {
		want = append(want, public.askedFor(of)...)
	}
	asked := strings.Split(public.taken(), "\n")
	var modules []string
	for _, at := range asked {
		// What the database is asked beside a module's two hashes — whether
		// it is there, and the tree they are proved to be in — is its own
		// business.
		if !strings.HasPrefix(at, "/sumdb/") || strings.Contains(at, "/lookup/") {
			modules = append(modules, at)
		}
	}
	if got, want := strings.Join(modules, "\n"), strings.Join(want, "\n"); got != want {
		t.Errorf("the check asked the two for\n%s\nwant\n%s", got, want)
	}
	if !strings.Contains(strings.Join(asked, "\n"), "/sumdb/"+public.name+"/tile/") {
		t.Errorf("the go command did not ask the database to prove what it said:\n%s", strings.Join(asked, "\n"))
	}
	if slept := clock.slept(t); slept != "" {
		t.Errorf("the check waited, for modules it was given at once:\n%s", slept)
	}
	// Nothing of it is kept: not in the machine's module cache, and not
	// where the go command notes what a database last said.
	r.nothingLeft(t)
	if _, err := os.Stat(filepath.Join(r.dir, "home", "go")); err == nil {
		t.Errorf("the check left the go command's notes in the home directory")
	}
	if got := r.git(t, r.checkout, "status", "--porcelain"); got != "" {
		t.Errorf("the check changed the checkout:\n%s", got)
	}

	// While it asks, and while it waits to ask again, the check says that
	// it still runs. The go command here takes as long over each asking
	// of the two as that takes, and so does the wait.
	env := r.env
	r.says = filepath.Join(r.dir, "says")
	untilSaid := "said=$(grep -c ': still running, ' '" + r.says + "'); tries=0\n" +
		"  while [ \"$(grep -c ': still running, ' '" + r.says + "')\" = \"$said\" ] && [ \"$tries\" -lt 100 ]; do\n" +
		"    \"$pause\" 0.1; tries=$((tries + 1))\n  done"
	pause, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	r.standIn(t, "go", "slow", "pause='"+pause+"'\ncase \"$1 $2 $GOPROXY\" in\n'mod download "+public.url+"')\n  "+untilSaid+" ;;\nesac")
	r.standIn(t, "sleep", "slow", "pause=$real\ncase \"$1\" in\n7)\n  "+untilSaid+"\n  exit 0 ;;\nesac")
	public.late["core/go"] = 1
	run = r.verifyFromOrigin(t, public.env("HEARTBEAT=1", "RELEASE_PUBLIC_EVERY=7", "RELEASE_PUBLIC_WAIT=600")...)
	r.env, r.says = env, ""
	if want := releaseVerified + public.gives(); run.exit != 0 || run.stdout != want {
		t.Fatalf("with a heartbeat: exit %d\n%s\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	for _, step := range []string{
		"asking the public proxy for core/go v0.0.1", "asking the public proxy for lang/go v0.0.1",
		"asking the public proxy for cmd/go v0.0.1", "waiting to ask the public proxy again",
	} {
		if !regexp.MustCompile(`(?m)^==> release-verify: ` + regexp.QuoteMeta(step) + `: still running, [1-9][0-9]*s elapsed$`).MatchString(run.stderr) {
			t.Errorf("the check does not say that %s still runs\n%s", quoted(step), quoted(run.stderr))
		}
	}
	if want := notYet("core/go v0.0.1", "7", public.notThere("core/go")); !strings.Contains(run.stderr, "\n"+want) {
		t.Errorf("the check does not say what it waits for:\n%s\nwant a line\n%s", quoted(run.stderr), quoted(want))
	}
	r.nothingLeft(t)
}

// The two fetch a version when it is first asked for, so a release just
// pushed may not be there: the check asks again, every twenty seconds,
// for what it was not given — and gives up when the time it has is over,
// with what the go command last said.
func TestReleaseVerifyWaitsForThePublicRoutes(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	public := newPublicRoutes(t, r)
	clock := r.holdClock(t)
	public.fetch(t, r.released(t)...)
	// Every go command that asks the two says here what it asks for, and
	// with what workspace and flags around it. (The proxy cannot tell: a
	// module the go command has, it does not ask for.)
	askings := filepath.Join(r.dir, "askings")
	r.standIn(t, "go", "held-clock", "case \"$1 $2 $GOPROXY\" in\n'mod download "+public.url+"')\n"+
		"  echo \"$4 GOWORK=$GOWORK GOFLAGS=$GOFLAGS\" >> '"+askings+"' ;;\nesac")
	count := func(asked, at string) int {
		times := 0
		for _, line := range strings.Split(asked, "\n") {
			if line == at {
				times++
			}
		}
		return times
	}

	// The library is not at the proxy for two askings, and the command is
	// there but not in the database for one. Each is asked for until it is
	// given, and no module that was given is asked for again. A wait says
	// why: what the go command has on the first module it was not given.
	public.late["lang/go"], public.unknown["cmd/go"] = 2, 1
	run := r.verifyFromOrigin(t, public.env()...)
	if want := releaseVerified + public.gives(); run.exit != 0 || run.stdout != want {
		t.Errorf("modules that come late: exit %d\n%s\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	if want := notYet("lang/go v0.0.1, cmd/go v0.0.1", "20", public.notThere("lang/go")) +
		notYet("lang/go v0.0.1", "20", public.notThere("lang/go")); run.stderr != want {
		t.Errorf("modules that come late: the check says\n%s\nwant\n%s", quoted(run.stderr), quoted(want))
	}
	if slept := clock.slept(t); slept != "20\n20\n" {
		t.Errorf("the check slept\n%s\nwant twenty seconds, twice", slept)
	}
	// Three askings: of every module, of the two not given, of the one. In
	// each the go command has no workspace — the check was run with this
	// checkout's named — and a module cache that can be removed.
	var want strings.Builder
	for _, of := range []string{"core/go", "lang/go", "cmd/go", "lang/go", "cmd/go", "lang/go"} {
		want.WriteString(releasePath + "/" + of + "@v0.0.1 GOWORK=off GOFLAGS=-modcacherw\n")
	}
	if asked, err := os.ReadFile(askings); err != nil || string(asked) != want.String() {
		t.Errorf("the go command was run to ask (%v)\n%s\nwant\n%s", err, asked, want.String())
	}
	asked := public.taken()
	for at, want := range map[string]int{
		public.askedFor("core/go")[0]: 1, public.askedFor("core/go")[2]: 1, public.askedFor("core/go")[3]: 1,
		public.askedFor("lang/go")[0]: 3, public.askedFor("lang/go")[2]: 1, public.askedFor("lang/go")[3]: 1,
		public.askedFor("cmd/go")[2]: 2, public.askedFor("cmd/go")[3]: 1,
	} {
		if got := count(asked, at); got != want {
			t.Errorf("%s was asked for %d times, want %d\n%s", at, got, want, asked)
		}
	}
	r.nothingLeft(t)

	// A module that never comes. The time given is forty seconds and the
	// pause twenty, written as some write them: the check asks at once,
	// at twenty seconds and at forty, and no later.
	public.late["lang/go"] = 1 << 20
	for _, tc := range []struct {
		name   string
		env    []string
		limit  string // the time it says it had
		pause  string // the pause it says it makes
		waits  int    // how many it makes
		asking int    // how many times it asks
	}{
		{"forty seconds", []string{"RELEASE_PUBLIC_WAIT=040", "RELEASE_PUBLIC_EVERY=020"}, "40", "20", 2, 3},
		// The time the check has when none is named: thirty-five minutes.
		{"the time it has", []string{"RELEASE_PUBLIC_EVERY=2100"}, "2100", "2100", 1, 2},
		{"no time at all", []string{"RELEASE_PUBLIC_WAIT=0"}, "0", "20", 0, 1},
	} {
		run := r.verifyFromOrigin(t, public.env(tc.env...)...)
		if want := gaveUp(public.url, public.name, "lang/go v0.0.1", tc.limit); run.exit != 1 || run.stdout != releaseVerified || !strings.HasSuffix(run.stderr, "\n"+want) {
			t.Errorf("%s: exit %d\n%s\n%s\nwant it to end\n%s", tc.name, run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
		}
		if got := strings.Count(run.stderr, notYet("lang/go v0.0.1", tc.pause, public.notThere("lang/go"))); got != tc.waits {
			t.Errorf("%s: the check says %d times that it asks again, want %d\n%s", tc.name, got, tc.waits, quoted(run.stderr))
		}
		// All the go command said at the last asking, and only then: once.
		if got := strings.Count(run.stderr, `404 Not Found\n\tserver response: not found: `); got != 1 {
			t.Errorf("%s: the check shows all of the go command's answer %d times, want the last one\n%s", tc.name, got, quoted(run.stderr))
		}
		if slept, want := clock.slept(t), strings.Repeat(tc.pause+"\n", tc.waits); slept != want {
			t.Errorf("%s: the check slept\n%s\nwant\n%s", tc.name, slept, want)
		}
		asked := public.taken()
		if got := count(asked, public.askedFor("lang/go")[0]); got != tc.asking {
			t.Errorf("%s: the library was asked for %d times, want %d\n%s", tc.name, got, tc.asking, asked)
		}
		if got := count(asked, public.askedFor("core/go")[0]); got != 1 {
			t.Errorf("%s: the kernel, given at once, was asked for %d times\n%s", tc.name, got, asked)
		}
		r.nothingLeft(t)
	}

	// A go command that says why on its error stream alone, as it does of
	// a setting it cannot read, is quoted from there.
	r.standIn(t, "go", "held-clock", "case \"$1 $2 $GOPROXY\" in\n'mod download "+public.url+"')\n"+
		"  echo 'go: made up: it cannot say' >&2\n  echo 'go: nor in two lines' >&2\n  exit 1 ;;\nesac")
	all := "core/go v0.0.1, lang/go v0.0.1, cmd/go v0.0.1"
	run = r.verifyFromOrigin(t, public.env("RELEASE_PUBLIC_WAIT=20")...)
	if want := notYet(all, "20", "go: made up: it cannot say") +
		strings.Repeat("go: made up: it cannot say\ngo: nor in two lines\n", 3) +
		gaveUp(public.url, public.name, all, "20"); run.exit != 1 || run.stdout != releaseVerified || run.stderr != want {
		t.Errorf("a go command that says why on its error stream: exit %d\n%s\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	if slept := clock.slept(t); slept != "20\n" {
		t.Errorf("the check slept\n%s\nwant twenty seconds, once", slept)
	}
	r.nothingLeft(t)
}

// A version that somebody asked for before its tag named what it names
// now is, at the proxy and in the database, what it was then — and stays
// so. The check does not wait for that to change: it says so at once.
func TestReleaseVerifyOfAVersionThePublicRoutesHaveAsItWas(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	public := newPublicRoutes(t, r)
	clock := r.holdClock(t)

	// The kernel is tagged by hand, and asked for: the proxy has it. Then
	// the tag is taken back, the kernel changes, and the release gives it
	// that version — the first it has, as far as the repository says.
	r.git(t, r.checkout, "tag", "core/go/v0.0.1")
	r.git(t, r.checkout, "push", "--quiet", "origin", "core/go/v0.0.1")
	public.fetch(t, "core/go@v0.0.1")
	was := r.fetched(t, filepath.Join(r.dir, "asked-then"), "core/go@v0.0.1")
	r.git(t, r.checkout, "push", "--quiet", "origin", ":refs/tags/core/go/v0.0.1")
	r.git(t, r.checkout, "tag", "-d", "core/go/v0.0.1")
	r.write(t, "core/go/more.go", "package core\n\n// More is what the kernel has since.\nconst More = true\n")
	r.onMain(t, "the kernel, changed")
	versions := r.released(t)
	public.fetch(t, versions...)
	is := r.fetched(t, filepath.Join(r.dir, "asked-now"), "core/go@v0.0.1")
	if was == is {
		t.Fatalf("the kernel's v0.0.1 is %s before and after: the test changed nothing", is)
	}

	// The proxy gives the version as it was, and the database has it so:
	// the go command takes it. It is not what the tag holds.
	run := r.verifyFromOrigin(t, public.env()...)
	want := "release-verify: core/go v0.0.1 from the public proxy (" + public.url + ") is not what its tag holds: " +
		"by the go command's hashes of its files and of its go.mod, the proxy gives " + was +
		", and the repository " + is + ". The checksum database (" + public.name + ") has the version as the proxy gives it, " +
		"and neither takes other content for a version it has: the tag was moved, or made again, after the version was first asked for, " +
		"and nobody who uses the proxy gets what it holds now. Release again: every module gets a new version\n"
	if run.exit != 1 || run.stdout != releaseVerified || run.stderr != want {
		t.Errorf("a proxy that has the version as it was: exit %d\n%s\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	r.nothingLeft(t)

	// The proxy lets go of what it had, and fetches the version anew: it
	// gives what the tag holds. The database keeps what it read, and the
	// go command refuses the version — from the proxy, for everybody.
	public.forget(t)
	public.fetch(t, versions...)
	run = r.verifyFromOrigin(t, public.env()...)
	want = "release-verify: core/go v0.0.1 from the public proxy (" + public.url + ") is not what the checksum database (" + public.name +
		") has for that version, and the go command refuses it. The database keeps a version as it was when it was first asked for: " +
		"the tag was moved, or made again, since. Release again: every module gets a new version\n"
	wasSum, _, _ := strings.Cut(was, " ")
	isSum, _, _ := strings.Cut(is, " ")
	if run.exit != 1 || run.stdout != releaseVerified || !strings.HasSuffix(run.stderr, "\n"+want) ||
		!strings.Contains(run.stderr, "SECURITY ERROR") || !strings.Contains(run.stderr, isSum) || !strings.Contains(run.stderr, wasSum) {
		t.Errorf("a database that has the version as it was: exit %d\n%s\n%s\nwant the go command's words, with both hashes, and then\n%s",
			run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	if slept := clock.slept(t); slept != "" {
		t.Errorf("the check waited for a version that will not change:\n%s", slept)
	}
	r.nothingLeft(t)
}

// The Release workflow is where the public routes are asked: by the one
// step that checks the release from GitHub — never in a dry run, which
// pushed nothing — and after CI has been started on main, which a proxy
// that is late must not hold back. The job is given the time that wait
// may take, and half an hour for all that comes before it.
func TestReleaseWorkflowAsksThePublicRoutes(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		text, err := os.ReadFile(filepath.Join(repoRoot(), filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	workflow := read(".github/workflows/release.yml")
	ci := strings.Index(workflow, "\n        if: ${{ !inputs.dry-run }}\n        run: gh workflow run ci.yml --ref main\n")
	check := strings.Index(workflow, "\n        if: ${{ !inputs.dry-run }}\n        run: scripts/release-verify.sh\n        env:\n          RELEASE_PUBLIC: '1'\n")
	if ci < 0 || check < ci || strings.Count(workflow, "scripts/release-verify.sh\n") != 1 {
		t.Errorf("the Release workflow starts CI on main at %d and checks the release from GitHub, with the public routes, at %d: "+
			"want both, after a release that was pushed, in that order, and no other run of the check", ci, check)
	}
	limit := regexp.MustCompile(`(?m)^limit=\$\{RELEASE_PUBLIC_WAIT:-([0-9]+)\} `).FindStringSubmatch(read("scripts/release-verify.sh"))
	given := regexp.MustCompile(`(?m)^    timeout-minutes: ([0-9]+)$`).FindAllStringSubmatch(workflow, -1)
	if limit == nil || len(given) != 1 {
		t.Fatalf("the check's wait is %v, and the Release job's time limits are %v: want one of each", limit, given)
	}
	wait, _ := strconv.Atoi(limit[1])
	minutes, _ := strconv.Atoi(given[0][1])
	if minutes*60 < wait+30*60 {
		t.Errorf("the Release job has %d minutes, and its last step may wait %d seconds on the public proxy: want half an hour besides", minutes, wait)
	}
}
