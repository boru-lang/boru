package sdk

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// The "remove" word is one of natives (natives.go).
//
// removeEntityHandler handles remove with an Entity object instance.
func removeEntityHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap := entityToAPIMap(args[0])
	return removeAPIHandler([]core.Value{core.NewMap(apiMap)}, ctx, stack, r)
}

// removeEntityOptsHandler handles remove with an Entity object instance and an options map.
// Sig is opts-first: args[0]=opts, args[1]=entity.
func removeEntityOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m, _ := core.AsMap(args[0])
	merged := entityToAPIMapWithOpts(args[1], _m, "query")
	return removeAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// removeAPIOptsHandler handles remove with {kind:"api",...} and an extra options map.
// The options map is merged into the query field of the API map.
// Sig is opts-first: args[0]=opts, args[1]=apiMap (pattern-matched).
func removeAPIOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m1, _ := core.AsMap(args[1])
	_m0, _ := core.AsMap(args[0])
	merged := mergeAPIOptions(_m1, _m0, "query")
	return removeAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// removeAPIHandler handles remove with {kind:"api", spec:String, entity:String, query:{...}}.
func removeAPIHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap, _ := core.AsMap(args[0])

	sdkInst, entityName, err := getSDK(apiMap, "remove", r)
	if err != nil {
		return nil, err
	}

	ent := sdkInst.Entity(entityName, nil)
	query, err := extractQuery(apiMap, "remove")
	if err != nil {
		return nil, err
	}
	result, err := ent.Remove(query, nil)
	if err != nil {
		return nil, sdkOpErr(err, fmt.Sprintf("remove: entity %q", entityName))
	}

	v, err := convertResultItem(result, "remove")
	if err != nil {
		return nil, err
	}

	return []core.Value{v}, nil
}

// removeRecordHandler handles remove on a record type (not a table).
// Returns an empty table.
func removeRecordHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewList([]core.Value{})}, nil
}

// removeHandler finds a record by its "id" field and removes it from the table.
// Returns the updated table. The map must contain an "id" field.
func removeHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	filter, _ := core.AsMap(args[0])
	_lst, _ := core.AsList(args[1])
	rows := _lst.Elems()

	idVal, ok := filter.Get("id")
	if !ok {
		return nil, fmt.Errorf("remove: filter must contain an \"id\" field")
	}
	id, err := core.AsString(idVal)
	if err != nil {
		return nil, err
	}

	found := false
	var result []core.Value
	for _, row := range rows {
		if !row.Parent().ConformsTo(core.TMap) {
			result = append(result, row)
			continue
		}
		rec, _ := core.AsMap(row)
		existing, ok := rec.Get("id")
		if ok {
			existingStr, _ := core.AsString(existing)
			if existingStr == id {
				found = true
				continue // skip this record
			}
		}
		result = append(result, row)
	}

	if !found {
		return nil, r.BoruError("remove_error", fmt.Sprintf("remove: no record found with id %q", id), "remove")
	}

	if result == nil {
		result = []core.Value{}
	}
	return []core.Value{core.NewList(result)}, nil
}
