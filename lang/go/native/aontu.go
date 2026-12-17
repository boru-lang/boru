package native

import (
	"strings"

	aontu "github.com/rjrodger/aontu/go"

	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// The aontu parser is the upstream Go port of rjrodger's aontu
// (github.com/rjrodger/aontu, the go/ module) — a CUE-inspired
// unification-based configuration dialect. The language adds it to
// boru:parselang as a `parse` kind of its own, after the tabnas kinds
// (modules/parselang_aontu.go), so
// `import "boru:parselang"` then `parse aontu '<text>'` parses, unifies, and
// generates a Node data structure of Maps and Lists — the resolved
// configuration, exactly like the JSON family. boru:model resolves a
// model's source with it too (modules/model.go).

// AontuParse parses, unifies, and generates aontu source into generic Go
// data (map[string]any, []any, and scalars), or an error. opts is accepted
// for interface uniformity with the tabnas parser family (TabnasParser);
// aontu's `parse`/`read` options are not yet surfaced, so it is ignored. It
// is the decoder the boru:parselang `aontu` kind is built from.
//
// Generate runs the full aontu pipeline (parse → unify → generate), so a
// conflict, an unresolvable reference, or a value that does not fully
// resolve to concrete data surfaces as an error.
//
// A relative include (@"file") is read against the process's working
// directory, as the default file operations read a relative path. The
// caller refuses an include first where the run's file access is restricted
// (AontuIncludeRefusal).
func AontuParse(src string, _ map[string]any) (any, error) {
	return aontu.New().Generate(src)
}

// AontuGenerate is AontuParse with relative includes read against base, a
// directory, rather than the process's working directory: what boru:model
// resolves a model's source with, so the model's own directory is where its
// includes are found without the process changing directory to get there.
func AontuGenerate(base, src string) (any, error) {
	return aontu.NewWithBase(base).Generate(src)
}

// aontu reads files in exactly one place: an include, @"path", which it
// reads itself with os.ReadFile. It offers no hook through which the host's
// file operations could answer instead, so neither the file capability nor
// the policy sees the read: under an in-memory file system, a mount, a
// policy that denies reads, or no file capability at all, an include read
// the real disk all the same (NUR560). Ruling 17 of
// design/CLI-BASE-LAYER.0.md settles it: an include is refused unless the
// run's file access is unrestricted — that is, unless reading the disk
// directly is what the run's own reads would do anyway.

// AontuIncludes reports whether aontu source may include a file. An include
// starts with aontu's '@' mark, and the test is on that byte alone, so an
// '@' inside a string or a comment counts too: a source that has one is
// refused where includes are, never let through on a reading of the
// grammar that could be wrong.
func AontuIncludes(src string) bool {
	return strings.IndexByte(src, '@') >= 0
}

// FileAccessUnrestricted reports whether r's file reads go to the real file
// system with nothing between: the host's file operations are the
// operating system's own (*capabilities.OSFileOps, the default), with no
// policy wrapped round them, and the program has not put an in-memory file
// system over them (`__sys.fs` with mem or overlay set). A host that
// installs file operations of its own, a mount (IO.mount), a policy, or no
// file capability restricts file access.
//
// The overlay a module body runs under during `boru check` is not a
// restriction: it models the body's writes, and the body's reads go to the
// host's file operations (core.CheckState.ModelEffects).
func FileAccessUnrestricted(r *Registry) bool {
	if fsStore := sysFsStore(r); fsStore != nil && (fsFlag(fsStore, "mem") || fsFlag(fsStore, "overlay")) {
		return false
	}
	_, isOS := HostFileOps(r).(*capabilities.OSFileOps)
	return isOS
}

// AontuIncludesRefused returns the refusal an aontu include meets on r, or
// nil when r's file access is unrestricted and aontu may read the file
// itself. word names the word refusing, as an error's word does.
//
// During a check pass an include is always refused. The pass folds a
// literal `parse aontu` source to its parsed result, and a fold must not
// read a file: `boru check` reads nothing, and the file can change before
// the run. The fold falls back to the dynamic type on the refusal, as on
// any other.
//
// The code says what would let the include through: capability_not_installed
// when the file capability is not installed, and permission_denied
// otherwise — a policy, a host's own file operations, a mount or an
// in-memory file system, each of which keeps the include's read from the
// disk.
func AontuIncludesRefused(r *Registry, word string) error {
	const hint = `aontu reads an included file from the disk itself, past the run's file operations, and an @ anywhere in the source counts as an include; inline the included text, write an @ inside an aontu string as \u0040, or run with unrestricted file access`
	if r.Check.IsActive() {
		return r.BoruErrorHint("permission_denied",
			"aontu: the source contains @, the mark of a file include, and a check reads no file", word, hint)
	}
	if _, absent := HostFileOps(r).(notInstalledFileOps); absent {
		return r.BoruErrorHint("capability_not_installed",
			"aontu: the source contains @, the mark of a file include, and the file capability is not installed", word, hint)
	}
	if !FileAccessUnrestricted(r) {
		return r.BoruErrorHint("permission_denied",
			"aontu: the source contains @, the mark of a file include, and the run's file access is restricted", word, hint)
	}
	return nil
}

// AontuIncludeRefusal refuses aontu source that may include a file
// (AontuIncludes) where r's file access does not let aontu read it
// (AontuIncludesRefused); source with no include is never refused.
func AontuIncludeRefusal(r *Registry, src, word string) error {
	if !AontuIncludes(src) {
		return nil
	}
	return AontuIncludesRefused(r, word)
}
