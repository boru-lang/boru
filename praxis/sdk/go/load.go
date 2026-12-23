package sdk

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// The "load" word is one of natives (natives.go).
//
// loadEntityHandler handles load with an Entity object instance.
func loadEntityHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap := entityToAPIMap(args[0])
	return loadAPIHandler([]core.Value{core.NewMap(apiMap)}, ctx, stack, r)
}

// loadEntityOptsHandler handles load with an Entity object instance and an options map.
// Sig is opts-first: args[0]=opts, args[1]=entity.
func loadEntityOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m, _ := core.AsMap(args[0])
	merged := entityToAPIMapWithOpts(args[1], _m, "query")
	return loadAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// loadAPIOptsHandler handles load with {kind:"api",...} and an extra options map.
// The options map is merged into the query field of the API map.
// Sig is opts-first: args[0]=opts, args[1]=apiMap (pattern-matched).
func loadAPIOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m1, _ := core.AsMap(args[1])
	_m0, _ := core.AsMap(args[0])
	merged := mergeAPIOptions(_m1, _m0, "query")
	return loadAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// loadAPIHandler handles load with {kind:"api", spec:String, entity:String, query:{...}}.
func loadAPIHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap, _ := core.AsMap(args[0])

	sdkInst, entityName, err := getSDK(apiMap, "load", r)
	if err != nil {
		return nil, err
	}

	ent := sdkInst.Entity(entityName, nil)
	query, err := extractQuery(apiMap, "load")
	if err != nil {
		return nil, err
	}
	result, err := ent.Load(query, nil)
	if err != nil {
		return nil, sdkOpErr(err, fmt.Sprintf("load: entity %q", entityName))
	}

	v, err := convertResultItem(result, "load")
	if err != nil {
		return nil, err
	}

	return []core.Value{v}, nil
}

// loadRecordHandler handles load on a record type (not a table).
// Returns an empty map.
func loadRecordHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewMap(core.NewOrderedMap())}, nil
}

// loadHandler finds and returns a single record matching the filter.
// Returns an error if no matching record is found.
func loadHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	filter, _ := core.AsMap(args[0])
	_lst, _ := core.AsList(args[1])
	rows := _lst.Elems()

	for _, row := range rows {
		if !row.Parent().ConformsTo(core.TMap) {
			continue
		}
		rec, _ := core.AsMap(row)
		if recordMatches(rec, filter) {
			return []core.Value{row}, nil
		}
	}

	return nil, r.BoruError("load_error", "load: no record found matching filter", "load")
}
