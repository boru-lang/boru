package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
)

// InstallNetExports is the test/host shim for `import "boru:net"`. It
// must transplant the accessor word extensions exactly as the real
// import does — otherwise a test using the shim and a guest using
// import would disagree about whether a Response answers .status.
func TestInstallNetExportsTransplants(t *testing.T) {
	r, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallNetExports(r); err != nil {
		t.Fatalf("InstallNetExports: %v", err)
	}
	// The bare accessor must now carry the Fetch overloads the module
	// exported; before the transplant it carried only the core sigs.
	fn := r.Lookup("dot")
	if fn == nil {
		t.Fatal("dot is not registered")
	}
	var sawFetch bool
	for _, sig := range fn.Signatures {
		for i := 0; i < sig.TotalArgs(); i++ {
			if len(sig.Args) > i && sig.Args[i] != nil &&
				strings.Contains(sig.Args[i].String(), "Fetch") {
				sawFetch = true
			}
		}
	}
	if !sawFetch {
		t.Error("InstallNetExports did not transplant the Fetch accessor overloads")
	}
	// The Net namespace carries the language's own two words, the API
	// words, beside praxis's.
	nv, ok := r.Defs.Top("Net")
	if !ok {
		t.Fatal("InstallNetExports did not bind Net")
	}
	net, _ := core.AsMap(nv)
	if net == nil {
		t.Fatalf("Net is %v, want the namespace map", nv)
	}
	for _, word := range []string{"fetch", "prepare", "direct", "connect", "listen"} {
		if _, ok := net.Get(word); !ok {
			t.Errorf("InstallNetExports bound a Net without %s", word)
		}
	}
}

// The language's boru:net is praxis's module with the API words added
// (netModule): prepare and direct are among its exports, each with the
// description and examples the language gives it, after fetch and before
// the socket words.
func TestNetModuleCarriesTheAPIWords(t *testing.T) {
	m := netModule()
	if m.Name != "net" {
		t.Fatalf("netModule().Name = %q, want net", m.Name)
	}
	for _, word := range []string{"prepare", "direct"} {
		if strings.TrimSpace(m.Docs[word]) == "" {
			t.Errorf("netModule has no description for %s", word)
		}
		if len(m.Examples[word]) == 0 {
			t.Errorf("netModule has no examples for %s", word)
		}
	}
	r, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	desc, err := m.Resolve(r)
	if err != nil {
		t.Fatalf("netModule().Resolve: %v", err)
	}
	net := desc.Exports["Net"]
	if net == nil {
		t.Fatalf("netModule exports %v, want a Net namespace", desc.Exports)
	}
	got := strings.Join(net.Keys(), " ")
	if !strings.HasPrefix(got, "fetch prepare direct listen accept connect-raw ") {
		t.Errorf("exports begin %q, want fetch, then prepare and direct, then the socket words", got)
	}
	v, _ := net.Get("prepare")
	fn, ok := core.FnDefOf(v.Data())
	if !ok || !strings.Contains(fn.Doc, "API descriptor") || len(fn.Examples) == 0 {
		t.Errorf("Net.prepare = %+v, want the language's description and examples", fn)
	}
}
