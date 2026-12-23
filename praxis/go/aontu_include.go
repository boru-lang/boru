package praxis

import (
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// aontu (github.com/rjrodger/aontu, the go/ module), the unification
// dialect the language's `parse aontu` kind and boru:model
// (praxis/sdk/go/model) read, reads files in exactly one place: an
// include, @"path", which it reads itself with os.ReadFile. It offers no
// hook through which the host's file operations could answer instead, so
// neither the file capability nor the policy sees the read: under an
// in-memory file system, a mount, a policy that denies reads, or no file
// capability at all, an include read the real disk all the same (NUR560).
// Ruling 17 of design/CLI-BASE-LAYER.0.md settles it: an include is
// refused unless the run's file access is unrestricted — that is, unless
// reading the disk directly is what the run's own reads would do anyway.
//
// The guard is here, not with aontu, because it reads only the run's file
// access: this package links no aontu, and each reader of aontu source
// asks it before handing the source over.

// AontuIncludes reports whether aontu source may include a file. An include
// starts with aontu's '@' mark, and the test is on that byte alone, so an
// '@' inside a string or a comment counts too: a source that has one is
// refused where includes are, never let through on a reading of the
// grammar that could be wrong.
func AontuIncludes(src string) bool {
	return strings.IndexByte(src, '@') >= 0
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
func AontuIncludesRefused(r *core.Registry, word string) error {
	const hint = `aontu reads an included file from the disk itself, past the run's file operations, and an @ anywhere in the source counts as an include; inline the included text, write an @ inside an aontu string as \u0040, or run with unrestricted file access`
	if r.Check.IsActive() {
		return r.BoruErrorHint("permission_denied",
			"aontu: the source contains @, the mark of a file include, and a check reads no file", word, hint)
	}
	if _, absent := HostFileOps(r).(NotInstalledFileOps); absent {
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
func AontuIncludeRefusal(r *core.Registry, src, word string) error {
	if !AontuIncludes(src) {
		return nil
	}
	return AontuIncludesRefused(r, word)
}
