package pure

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// opsReg is a registry with this package's sets and nothing else, ready to
// run: what the internal tests of the arithmetic words run on.
//
// A Micron of a content kind cannot be made here: its kinds' constructor is
// the content layer's (content.InstallMicronIdeals). The tests below build
// the kernel's own kinds, Pathon and Qion, from Go, and a kind they need
// otherwise is minted on the registry (mintMicron). What needs a kind made
// or rebuilt through `make` is tested on the whole language, in
// lang/go/native/scalar_micron_ops_test.go.
func opsReg(t *testing.T) *core.Registry {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.InitRootContext()
	if err := Register(r); err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return r
}

// mirrorReg is opsReg in check mode, for the check-mode mirrors; the mode
// ends with the test.
func mirrorReg(t *testing.T) *core.Registry {
	t.Helper()
	r := opsReg(t)
	t.Cleanup(r.Check.Begin())
	return r
}

// mintMicron is a Micron kind named name, minted on r.
func mintMicron(r *core.Registry, name string) *core.Type {
	return r.Types.MintType(name, core.TMicron)
}

// micronOf is a Micron of kind with the fields given as name, value pairs.
func micronOf(kind *core.Type, fields ...any) core.Value {
	m := core.NewOrderedMap()
	for i := 0; i+1 < len(fields); i += 2 {
		m.Set(fields[i].(string), fields[i+1].(core.Value))
	}
	return core.NewValueRaw(kind, core.MicronPayload{Fields: m})
}

// qion is the Qion amount code amount, built as content's constructor
// builds one: a Micron of the kernel's kind with its two fields.
func qion(code string, amount int64) core.Value {
	return micronOf(core.TQion, "code", core.NewString(code), "amount", core.NewInteger(amount))
}

// depthMaps is the integer 1 inside n maps, each holding the next under
// "k".
func depthMaps(n int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < n; i++ {
		m := core.NewOrderedMap()
		m.Set("k", v)
		v = core.NewMap(m)
	}
	return v
}

// depthList is the integer 1 inside n lists.
func depthList(n int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < n; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// selfMap is a flex map that holds itself under "self".
func selfMap() core.Value {
	om := core.NewOrderedMap()
	om.Set("a", core.NewInteger(1))
	m := core.NewFlexMap(om)
	om.Set("self", m)
	return m
}

// selfXml is a flex element that holds itself as its last child.
func selfXml() core.Value {
	x := core.NewFlexXml("a", nil, []core.Value{core.NewXmlElement("b", nil, nil)})
	fd, _ := core.AsFlexXml(x)
	fd.Cren = append(fd.Cren, x)
	return x
}

// xmlAround is child inside n elements.
func xmlAround(n int, child core.Value) core.Value {
	v := core.NewXmlElement("e", nil, []core.Value{child})
	for i := 1; i < n; i++ {
		v = core.NewXmlElement("e", nil, []core.Value{v})
	}
	return v
}

// refusedOnce runs f and reports whether the process counted exactly one
// depth refusal while it ran.
func refusedOnce(f func()) bool {
	before := core.ValueDepthRefusals()
	f()
	return core.ValueDepthRefusals()-before == 1
}

// refusedWith runs f and reports whether it raised the depth refusal,
// counted once.
func refusedWith(f func() error) bool {
	var err error
	return refusedOnce(func() { err = f() }) && core.IsValueTooDeep(err)
}

// listOf is a List of elems.
func listOf(elems ...core.Value) core.Value { return core.NewList(elems) }

// entityInst is a Resource instance with an Entity's fields: kind, spec
// and entity.
func entityInst() core.Value {
	fields := core.NewOrderedMap()
	fields.Set("kind", core.NewString("api"))
	fields.Set("spec", core.NewString("fakespec"))
	fields.Set("entity", core.NewString("planet"))
	return core.NewResourceInstance(core.TResource, core.ResourceInstanceInfo{Fields: fields})
}
