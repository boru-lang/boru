package basic

// DefName — the word name a Word, an Atom or a String carries, as def,
// undef and the type words take it — moved down to the kernel
// (core/go/core_helpers.go); aliases.go keeps the spelling here.

// DefStackOnly returns true if the name word carries the /s modifier,
// indicating the defined word should be stack-only (not forward
// precedence).
func DefStackOnly(v Value) bool {
	if IsWord(&v) {
		_as2, _ := AsWord(&v)
		return _as2.ForceStack
	}
	return false
}
