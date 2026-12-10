package native

import "testing"

// pureSig is the signature of word whose argument types are args, as the
// default registry holds it. The flex and storage words are pure's
// (pure.InstallFlex, pure.InstallStorage), and their handlers and
// check-mode models are unexported there: the tests here that pin how they
// treat what lang's words build (an inject result, a typed def) reach
// them through the registered signature.
func pureSig(t *testing.T, word string, args ...*Type) Signature {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	fn := r.Lookup(word)
	if fn == nil {
		t.Fatalf("no word %s", word)
	}
	for _, s := range fn.Signatures {
		if len(s.Args) != len(args) {
			continue
		}
		same := true
		for i, a := range args {
			if !s.Args[i].Equal(a) {
				same = false
				break
			}
		}
		if same {
			return s
		}
	}
	t.Fatalf("%s has no signature over %v", word, args)
	return Signature{}
}
