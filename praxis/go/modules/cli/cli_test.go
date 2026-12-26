package cli

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
)

// boru:cli builds on a language praxis assembles, without lang: its
// namespace is Cli, each export a function carrying its provenance and the
// summary describe shows, and its docs name exactly what it exports.
func TestModuleExportsTheDocumentedWords(t *testing.T) {
	m := Module(host())
	if m.Name != "cli" {
		t.Errorf("name %q, want cli", m.Name)
	}
	desc, err := m.Resolve(newParent(t, host()))
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:cli" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:cli native", desc.Ref, desc.Kind)
	}
	if got := slices.Sorted(maps.Keys(desc.Exports)); !slices.Equal(got, []string{"Cli"}) {
		t.Fatalf("namespaces %v, want Cli", got)
	}
	exports := desc.Exports["Cli"]
	if got, want := slices.Sorted(slices.Values(exports.Keys())), slices.Sorted(maps.Keys(m.Docs)); !slices.Equal(got, want) {
		t.Errorf("exports %v, docs %v", got, want)
	}
	for _, key := range exports.Keys() {
		v, _ := exports.Get(key)
		fn, ok := core.FnDefCopy(v.Data())
		if !ok {
			t.Errorf("Cli.%s is not a function", key)
			continue
		}
		if fn.Module != "boru:cli" || fn.Export != "Cli" || fn.Doc != m.Docs[key] {
			t.Errorf("Cli.%s: provenance %s %s, summary %q", key, fn.Module, fn.Export, fn.Doc)
		}
	}
}

// The pure words answer on that language as they do in lang's: parse
// counts a repeated short flag and keeps the positional, and usage renders
// the spec's help.
func TestParseAndUsage(t *testing.T) {
	parent := newParent(t, host())
	got := canonRun(t, parent, `import "boru:cli"
		Cli.parse {name:"t" flags:[{name:"verbose" short:"v" kind:"count"}] args:{name:"files" min:0 max:9}} ["-vv" "x"]`)
	if want := "{ok:true flags:{verbose:2} args:['x'] command:none}"; got != want {
		t.Errorf("Cli.parse = %s, want %s", got, want)
	}
	usage := canonRun(t, parent, `Cli.usage {name:"t" summary:"a tool" flags:[{name:"verbose" short:"v" kind:"count" help:"more"}]}`)
	for _, want := range []string{"t - a tool", "usage: t [options]", "-v, --verbose  more"} {
		if !strings.Contains(usage, want) {
			t.Errorf("Cli.usage lacks %q:\n%s", want, usage)
		}
	}
}

// The module's settings: a coverage run sees its body as boru:cli, and its
// home takes the importer's slots the host names, as Cli.main reads the
// program's environment and streams.
func TestModuleSettings(t *testing.T) {
	type slot struct{}
	h := host("slot-env")
	parent := newParent(t, h)
	want := &slot{}
	if err := parent.Capabilities.Set("slot-env", want); err != nil {
		t.Fatal(err)
	}
	desc, err := Module(h).Resolve(parent)
	if err != nil {
		t.Fatal(err)
	}
	if src, ok := parent.CoverSource("boru:cli"); !ok || src != source {
		t.Error("the importer has not got the body as the coverage source boru:cli")
	}
	if desc.Src.CoverID() != "boru:cli" {
		t.Errorf("the home's coverage id is %q", desc.Src.CoverID())
	}
	if got, ok, _ := desc.Src.Capabilities.Get("slot-env"); !ok || got != want {
		t.Error("the home did not take the importer's slot")
	}
}

// With no home to run in, the module is refused, naming itself.
func TestModuleRefusedWithoutAHome(t *testing.T) {
	noHome := errors.New("no home")
	h := bodymod.Host{NewRegistry: func(*core.Registry) (*core.Registry, error) { return nil, noHome }}
	if _, err := Module(h).Build(newParent(t, h)); !errors.Is(err, noHome) || !strings.HasPrefix(err.Error(), "cli: init: ") {
		t.Errorf("build without a home: %v", err)
	}
}
