package format

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// TestEmitKindEncodeNoPanic feeds type-literals and non-concrete values to
// every EmitKind.Encode and asserts it returns (a string or an error) rather
// than panicking — the Panic Prevention discipline applied to the canonical
// emitter core.
func TestEmitKindEncodeNoPanic(t *testing.T) {
	bad := []core.Value{
		core.NewTypeLiteral(core.TMap),
		core.NewTypeLiteral(core.TList),
		core.NewTypeLiteral(core.TString),
		core.NewTypeLiteral(core.TAny),
		core.NewTypeLiteral(core.TXml),
		core.NewTypedMap(core.NewTypeLiteral(core.TString)),
		core.NewDynamicCarrier(core.TMap),
		core.NewDynamicCarrier(core.TList),
	}
	for _, k := range EmitKinds() {
		for i, v := range bad {
			func() {
				defer func() {
					if rec := recover(); rec != nil {
						t.Fatalf("emit %s case %d: Encode panicked: %v", k.Name, i, rec)
					}
				}()
				// Both nil opts and an empty opts map must be panic-safe.
				_, _ = k.Encode(v, nil)
				_, _ = k.Encode(v, map[string]any{})
			}()
		}
	}
}

// TestNaturalEmitKindNoPanic asserts NaturalEmitKind never panics on
// type-literal / non-concrete inputs and resolves the documented natural
// targets for concrete values.
func TestNaturalEmitKindNoPanic(t *testing.T) {
	for _, v := range []core.Value{
		core.NewTypeLiteral(core.TMap),
		core.NewTypeLiteral(core.TAny),
		core.NewDynamicCarrier(core.TList),
	} {
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("NaturalEmitKind panicked: %v", rec)
				}
			}()
			NaturalEmitKind(v)
		}()
	}
	// Concrete naturals.
	if name, ok := NaturalEmitKind(core.NewMap(core.NewOrderedMap())); !ok || name != "json" {
		t.Errorf("Map natural = %q,%v; want json,true", name, ok)
	}
	if name, ok := NaturalEmitKind(core.NewList(nil)); !ok || name != "json" {
		t.Errorf("List natural = %q,%v; want json,true", name, ok)
	}
	// A table from read/CSVFormat.Decode is a TList carrying a TableData
	// payload (its Parent does NOT conform to TTable) — its natural format must
	// still resolve to csv, not the generic-list json.
	fields := core.NewOrderedMap()
	fields.Set("name", core.NewTypeLiteral(core.TString))
	row := core.NewOrderedMap()
	row.Set("name", core.NewString("alice"))
	table := core.NewValueRaw(core.TList, core.TableData{
		Record: core.RecordTypeInfo{Fields: fields},
		Rows:   []core.Value{core.NewMap(row)},
	})
	if name, ok := NaturalEmitKind(table); !ok || name != "csv" {
		t.Errorf("TableData natural = %q,%v; want csv,true", name, ok)
	}
}
