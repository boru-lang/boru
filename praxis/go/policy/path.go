package policy

import "path/filepath"

// CleanPath is the spelling of a path that a rule over paths is matched
// against: the path cleaned lexically — `.` and `..` resolved, repeated
// separators collapsed, on Windows either slash a separator — and
// written with forward slashes. "" stays "" (a temp entry's directory
// left to the backend is gated as that literal token).
//
// A glob that spans separators, `**`, matches `..` as readily as a name,
// so a rule matched against a path as written does not say what it
// seems to: under `allow read where path ["allowed/**"]`,
// `allowed/../secret` read the file beside `allowed/`, and
// `/srv/data/../../etc/passwd` passed `/srv/data/**`. Matched against
// its clean form, `allowed/../secret` is `secret`, and `./allowed/x`
// is `allowed/x`, which the rule admits (NUR562).
//
// The clean form is lexical: it reads `a/..` as nothing, where a file
// system that meets a symbolic link at `a` reads the link's parent. So
// a caller that checks the clean form must open the clean form too —
// the permissioned file operations hand the inner operations the very
// path they checked — or a link with `..` after it walks out of what
// the rule allowed. A link that a rule's tree already holds is a name
// in that tree, and the rule admits what it points at.
func CleanPath(p string) string {
	if p == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(p))
}

// MatchedArgs is args as a check over scopeName matches them: a fileops
// check's path arguments, `path` and `to`, in clean form (CleanPath), and
// every other argument as given. Check matches these, and a tool that shows
// a check — `boru policy explain` — shows them. The map given is never
// written; one with nothing to clean is returned as it is.
func MatchedArgs(scopeName string, args Args) Args {
	if scopeName != "fileops" {
		return args
	}
	return cleanPathArgs(args)
}

// pathArgs are the arguments of a fileops check that name a file: the
// file the operation acts on, and the second one of a rename or a link.
var pathArgs = [...]string{"path", "to"}

// cleanPathArgs returns args with each path argument in its clean form
// (CleanPath), so a fileops rule matches the clean form whoever asks:
// the permissioned file operations, `boru policy explain`, or a host
// that checks a path itself. It copies args only when a value changes;
// the caller's map is never written.
func cleanPathArgs(args Args) Args {
	out, copied := args, false
	for _, key := range pathArgs {
		raw, ok := args[key].(string)
		if !ok {
			continue
		}
		clean := CleanPath(raw)
		if clean == raw {
			continue
		}
		if !copied {
			out = make(Args, len(args))
			for k, v := range args {
				out[k] = v
			}
			copied = true
		}
		out[key] = clean
	}
	return out
}
