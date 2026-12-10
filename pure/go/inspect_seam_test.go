package pure

import (
	core "github.com/boru-lang/boru/core/go"

	"testing"
)

// Wave-7 coverage for inspect.go's buildTypeInspection: the
// record-shape, object-type (with parent + inherited fields), table-type,
// disjunct, typed-list and typed-map switch arms
// (design/TEST-SEAMS.10.md). Each is driven through inspectTypeHandler,
// the real `inspect V` entry point.

func inspectKind(t *testing.T, r *core.Registry, tv core.Value) string {
	t.Helper()
	out, err := inspectTypeHandler([]core.Value{tv}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("inspect = %v / %v", out, err)
	}
	m, _ := core.AsMap(out[0])
	if m == nil {
		t.Fatalf("inspect result not a map: %v", out[0])
	}
	if k, ok := m.Get("kind"); ok {
		s, _ := core.AsAtom(k)
		return s
	}
	return ""
}

func TestInspectRecordShape(t *testing.T) {
	r := opsReg(t)
	shape, err := runSrc(t, r, "{a:Integer}")
	if err != nil || len(shape) != 1 || !core.IsRecordShape(shape[0]) {
		t.Fatalf("could not build record shape: %v / %v", shape, err)
	}
	if k := inspectKind(t, r, shape[0]); k != "record" {
		t.Fatalf("record-shape inspect kind = %q, want record", k)
	}
}

func TestInspectDisjunctTypedListMap(t *testing.T) {
	r := opsReg(t)
	cases := map[string]string{
		"(Integer tor String)": "disjunct",
		"[:Integer]":           "typed_list",
		"{:Integer}":           "typed_map",
	}
	for src, want := range cases {
		out, err := runSrc(t, r, src)
		if err != nil || len(out) != 1 {
			t.Fatalf("build %q: %v / %v", src, out, err)
		}
		if k := inspectKind(t, r, out[0]); k != want {
			t.Fatalf("inspect %q kind = %q, want %q", src, k, want)
		}
	}
}

func TestInspectObjectTypeWithParent(t *testing.T) {
	r := opsReg(t)
	// A parent object type contributing an inherited field, plus a child
	// that references it — exercises the parent-name and AllFields arms.
	pfields := core.NewOrderedMap()
	pfields.Set("base", core.NewTypeLiteral(core.TString))
	parent := core.ClassTypeInfo{Fields: pfields, ID: core.GenerateObjectTypeID(), Name: "Object/Base"}

	cfields := core.NewOrderedMap()
	cfields.Set("x", core.NewTypeLiteral(core.TInteger))
	child := core.ClassTypeInfo{Fields: cfields, ID: core.GenerateObjectTypeID(), Name: "Object/Child", Parent: &parent}

	tv := core.NewClassType(core.TClass, child)
	if k := inspectKind(t, r, tv); k != "object" {
		t.Fatalf("object-type inspect kind = %q, want object", k)
	}
}

func TestInspectTableType(t *testing.T) {
	r := opsReg(t)
	rfields := core.NewOrderedMap()
	rfields.Set("a", core.NewTypeLiteral(core.TInteger))
	tv := core.NewTableType(core.RecordTypeInfo{Fields: rfields})
	if !core.IsTableType(tv) {
		t.Fatalf("NewTableType did not build a table type: %v", tv)
	}
	if k := inspectKind(t, r, tv); k != "table" {
		t.Fatalf("table-type inspect kind = %q, want table", k)
	}
}
