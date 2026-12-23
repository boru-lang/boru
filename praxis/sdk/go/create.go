package sdk

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// The "create" word is one of natives (natives.go). Handlers below
// cover the SDK/table/record overloads.
//
// createEntityHandler handles create with an Entity object instance.
func createEntityHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap := entityToAPIMap(args[0])
	return createAPIHandler([]core.Value{core.NewMap(apiMap)}, ctx, stack, r)
}

// createEntityOptsHandler handles create with an Entity object instance and a data map.
// Sig is opts-first: args[0]=data, args[1]=entity.
func createEntityOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m, _ := core.AsMap(args[0])
	merged := entityToAPIMapWithOpts(args[1], _m, "data")
	return createAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// createAPIOptsHandler handles create with {kind:"api",...} and an extra data map.
// The options map is merged into the data field of the API map.
// Sig is opts-first: args[0]=data, args[1]=apiMap (pattern-matched).
func createAPIOptsHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_m1, _ := core.AsMap(args[1])
	_m0, _ := core.AsMap(args[0])
	merged := mergeAPIOptions(_m1, _m0, "data")
	return createAPIHandler([]core.Value{core.NewMap(merged)}, ctx, stack, r)
}

// createAPIHandler handles create with {kind:"api", spec:String, entity:String, data:{...}}.
func createAPIHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap, _ := core.AsMap(args[0])

	sdkInst, entityName, err := getSDK(apiMap, "create", r)
	if err != nil {
		return nil, err
	}

	ent := sdkInst.Entity(entityName, nil)
	data, err := extractData(apiMap, "create")
	if err != nil {
		return nil, err
	}
	result, err := ent.Create(data, nil)
	if err != nil {
		return nil, sdkOpErr(err, fmt.Sprintf("create: entity %q", entityName))
	}

	v, err := convertResultItem(result, "create")
	if err != nil {
		return nil, err
	}

	return []core.Value{v}, nil
}

// createRecordHandler handles create on a record type (not a table).
// Returns an empty table.
func createRecordHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewList([]core.Value{})}, nil
}

// createHandler appends a new record to the table.
// The map must contain an "id" field. If a record with the same id already
// exists, an error is returned.
func createHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	rec, _ := core.AsMap(args[0])
	_lst, _ := core.AsList(args[1])
	rows := _lst.Elems()

	idVal, ok := rec.Get("id")
	if !ok {
		return nil, fmt.Errorf("create: record must contain an \"id\" field")
	}
	id, err := core.AsString(idVal)
	if err != nil {
		return nil, fmt.Errorf("create: id: %w", err)
	}

	// Check for duplicate id.
	for _, row := range rows {
		if !row.Parent().ConformsTo(core.TMap) {
			continue
		}
		m, _ := core.AsMap(row)
		if existing, ok := m.Get("id"); ok {
			existingStr, _ := core.AsString(existing)
			if existingStr == id {
				return nil, r.BoruError("create_error", fmt.Sprintf("create: record with id %q already exists", id), "create")
			}
		}
	}

	result := make([]core.Value, len(rows)+1)
	copy(result, rows)
	result[len(rows)] = args[0]
	return []core.Value{core.NewList(result)}, nil
}
