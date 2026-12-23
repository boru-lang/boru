package sdk

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// The "update" word is one of natives (natives.go).
//
// updateEntityHandler handles update with an Entity object instance.
func updateEntityHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap := entityToAPIMap(args[0])
	return updateAPIHandler([]core.Value{core.NewMap(apiMap)}, ctx, stack, r)
}

// updateEntityOptsHandler handles update with an Entity object instance and a data map.
// Sig is opts-first: args[0]=data, args[1]=entity.
func updateEntityOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m, _ := core.AsMap(args[0])
	merged := entityToAPIMapWithOpts(args[1], _m, "data")
	return updateAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// updateAPIOptsHandler handles update with {kind:"api",...} and an extra data map.
// The options map is merged into the data field of the API map.
// Sig is opts-first: args[0]=data, args[1]=apiMap (pattern-matched).
func updateAPIOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m1, _ := core.AsMap(args[1])
	_m0, _ := core.AsMap(args[0])
	merged := mergeAPIOptions(_m1, _m0, "data")
	return updateAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// updateAPIHandler handles update with {kind:"api", spec:String, entity:String, data:{...}}.
func updateAPIHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap, _ := core.AsMap(args[0])

	sdkInst, entityName, err := getSDK(apiMap, "update", r)
	if err != nil {
		return nil, err
	}

	ent := sdkInst.Entity(entityName, nil)
	data, err := extractData(apiMap, "update")
	if err != nil {
		return nil, err
	}
	result, err := ent.Update(data, nil)
	if err != nil {
		return nil, sdkOpErr(err, fmt.Sprintf("update: entity %q", entityName))
	}

	v, err := convertResultItem(result, "update")
	if err != nil {
		return nil, err
	}

	return []core.Value{v}, nil
}

// updateRecordHandler handles update on a record type (not a table).
// Returns an empty table.
func updateRecordHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewList([]core.Value{})}, nil
}

// updateHandler finds a record by its "id" field and merges the provided
// fields into it. Returns the updated table. The map must contain an "id" field.
func updateHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	patch, _ := core.AsMap(args[0])
	_lst, _ := core.AsList(args[1])
	rows := _lst.Elems()

	idVal, ok := patch.Get("id")
	if !ok {
		return nil, fmt.Errorf("update: record must contain an \"id\" field")
	}
	id, err := core.AsString(idVal)
	if err != nil {
		return nil, fmt.Errorf("update: id: %w", err)
	}

	found := false
	result := make([]core.Value, len(rows))
	for i, row := range rows {
		if !row.Parent().ConformsTo(core.TMap) {
			result[i] = row
			continue
		}
		rec, _ := core.AsMap(row)
		existing, ok := rec.Get("id")
		if !ok {
			result[i] = row
			continue
		}
		existingStr, _ := core.AsString(existing)
		if existingStr != id {
			result[i] = row
			continue
		}

		// Merge: copy existing fields, then overlay patch fields.
		merged := core.NewOrderedMap()
		for _, key := range rec.Keys() {
			v, _ := rec.Get(key)
			merged.Set(key, v)
		}
		for _, key := range patch.Keys() {
			v, _ := patch.Get(key)
			merged.Set(key, v)
		}
		result[i] = core.NewMap(merged)
		found = true
	}

	if !found {
		return nil, r.BoruError("update_error", fmt.Sprintf("update: no record found with id %q", id), "update")
	}

	return []core.Value{core.NewList(result)}, nil
}
