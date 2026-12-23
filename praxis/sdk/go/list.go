package sdk

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// The "list" word is one of natives (natives.go). This file keeps the
// SDK/table/record-type handlers along with shared helpers
// (recordMatches, valuesEqual) used by load/update/remove.
//
// listEntityHandler handles list with an Entity object instance.
func listEntityHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap := entityToAPIMap(args[0])
	return listAPIHandler([]core.Value{core.NewMap(apiMap)}, ctx, stack, r)
}

// listEntityOptsHandler handles list with an Entity object instance and an options map.
// Sig is opts-first per the data-last principle: args[0]=opts, args[1]=entity.
func listEntityOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m, _ := core.AsMap(args[0])
	merged := entityToAPIMapWithOpts(args[1], _m, "query")
	return listAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// listAPIOptsHandler handles list with {kind:"api",...} and an extra options map.
// The options map is merged into the query field of the API map.
// Sig is opts-first: args[0]=opts, args[1]=apiMap (pattern-matched).
func listAPIOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m1, _ := core.AsMap(args[1])
	_m0, _ := core.AsMap(args[0])
	merged := mergeAPIOptions(_m1, _m0, "query")
	return listAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// listAPIHandler handles list with {kind:"api", spec:String, entity:String}.
// It uses the UniversalManager to create/cache an SDK, then calls entity.List().
// An optional query field ({query:{...}}) is passed as the reqmatch filter.
func listAPIHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap, _ := core.AsMap(args[0])

	sdkInst, entityName, err := getSDK(apiMap, "list", r)
	if err != nil {
		return nil, err
	}

	ent := sdkInst.Entity(entityName, nil)
	query, err := extractQuery(apiMap, "list")
	if err != nil {
		return nil, err
	}
	result, err := ent.List(query, nil)
	if err != nil {
		return nil, sdkOpErr(err, fmt.Sprintf("list: entity %q", entityName))
	}

	items, _ := result.([]any)
	rows, err := convertResultList(items, "list")
	if err != nil {
		return nil, err
	}

	return []core.Value{core.NewList(rows)}, nil
}

// listAllHandler returns all records from a table as a list.
func listAllHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_lst, _ := core.AsList(args[0])
	rows := _lst.Elems()
	result := make([]core.Value, len(rows))
	copy(result, rows)
	return []core.Value{core.NewList(result)}, nil
}

// listFilterHandler returns records from a table that match the given map.
// A record matches when every key-value pair in the filter map has an equal
// value in the corresponding record field. Sig is opts-first: args[0]=filter,
// args[1]=list.
func listFilterHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_lst, _ := core.AsList(args[1])
	rows := _lst.Elems()
	filter, _ := core.AsMap(args[0])

	var matched []core.Value
	for _, row := range rows {
		if !row.Parent().ConformsTo(core.TMap) {
			continue
		}
		rec, _ := core.AsMap(row)
		if recordMatches(rec, filter) {
			matched = append(matched, row)
		}
	}

	if matched == nil {
		matched = []core.Value{}
	}
	return []core.Value{core.NewList(matched)}, nil
}

// listRecordAllHandler handles list on a record type (not a table).
// Returns an empty table.
func listRecordAllHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewList([]core.Value{})}, nil
}

// listRecordFilterHandler handles list on a record type with a filter.
// Returns an empty table.
func listRecordFilterHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewList([]core.Value{})}, nil
}

// recordMatches reports whether all key-value pairs in filter are present
// in rec with equal values. Equality is checked by comparing Value.String()
// representations for scalar types and structural equality for others.
func recordMatches(rec core.ReadMap, filter core.ReadMap) bool {
	for _, key := range filter.Keys() {
		filterVal, _ := filter.Get(key)
		recVal, ok := rec.Get(key)
		if !ok {
			return false
		}
		if !valuesEqual(filterVal, recVal) {
			return false
		}
	}
	return true
}

// valuesEqual checks equality between two values using type-aware comparison.
func valuesEqual(a, b core.Value) bool {
	switch {
	case a.Parent().ConformsTo(core.TInteger) && b.Parent().ConformsTo(core.TInteger):
		ai, _ := core.AsInteger(a)
		bi, _ := core.AsInteger(b)
		return ai == bi
	case a.Parent().ConformsTo(core.TString) && b.Parent().ConformsTo(core.TString):
		as, _ := core.AsString(a)
		bs, _ := core.AsString(b)
		return as == bs
	case a.Parent().ConformsTo(core.TBoolean) && b.Parent().ConformsTo(core.TBoolean):
		ab, _ := core.AsBoolean(a)
		bb, _ := core.AsBoolean(b)
		return ab == bb
	case a.Parent().Equal(core.TAtom) && b.Parent().Equal(core.TAtom):
		aa, _ := core.AsAtom(a)
		ba, _ := core.AsAtom(b)
		return aa == ba
	// Cross-type: atom and string are interchangeable for equality.
	case a.Parent().Equal(core.TAtom) && b.Parent().ConformsTo(core.TString):
		aa, _ := core.AsAtom(a)
		bs, _ := core.AsString(b)
		return aa == bs
	case a.Parent().ConformsTo(core.TString) && b.Parent().Equal(core.TAtom):
		as, _ := core.AsString(a)
		ba, _ := core.AsAtom(b)
		return as == ba
	default:
		return a.String() == b.String()
	}
}
