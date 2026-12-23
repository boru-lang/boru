package sdk

import (
	core "github.com/boru-lang/boru/core/go"
)

// natives holds the entity words — list, create, load, update and remove
// over an SDK resource entity, an API map, or a table or record of plain
// data — which Install installs as the set praxis/sdk. The language's
// other data words are pure's sets (pure/go): the list words
// (pure.InstallList), quote and its siblings (pure.InstallQuote), walk
// (pure.InstallWalk) and istype (pure.InstallTypes).
var natives = []core.NativeFunc{
	// ---- list (table query) ----
	{
		Name: "list",

		Signatures: []core.Signature{
			// Every form — entity, API, table, record — builds a NewList.
			{Args: []*core.Type{core.TMap, core.TResourceEntity}, Impl: core.Go(listEntityOptsHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TResourceEntity}, Impl: core.Go(listEntityHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(listAPIOptsHandler), Patterns: map[int]core.Value{1: apiPatternValue()}, Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap}, Impl: core.Go(listAPIHandler), Patterns: map[int]core.Value{0: apiPatternValue()}, Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TList}, Impl: core.Go(listFilterHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TList}, Impl: core.Go(listAllHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(listRecordFilterHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap}, Impl: core.Go(listRecordAllHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
		},
	},

	// ---- create ----
	{
		Name: "create",

		Signatures: []core.Signature{
			// Entity / API forms return whatever the SDK yields (convertResultItem): Any.
			{Args: []*core.Type{core.TMap, core.TResourceEntity}, Impl: core.Go(createEntityOptsHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TResourceEntity}, Impl: core.Go(createEntityHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(createAPIOptsHandler), Patterns: map[int]core.Value{1: apiPatternValue()}, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap}, Impl: core.Go(createAPIHandler), Patterns: map[int]core.Value{0: apiPatternValue()}, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			// Table / record forms always build a NewList.
			{Args: []*core.Type{core.TMap, core.TList}, Impl: core.Go(createHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(createRecordHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
		},
	},

	// ---- load ----
	{
		Name: "load",

		Signatures: []core.Signature{
			// Entity / API forms return whatever the SDK yields (convertResultItem): Any.
			{Args: []*core.Type{core.TMap, core.TResourceEntity}, Impl: core.Go(loadEntityOptsHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TResourceEntity}, Impl: core.Go(loadEntityHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(loadAPIOptsHandler), Patterns: map[int]core.Value{1: apiPatternValue()}, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap}, Impl: core.Go(loadAPIHandler), Patterns: map[int]core.Value{0: apiPatternValue()}, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			// The table form returns the matched Map row (non-map rows are
			// skipped; no match raises); the record form an empty Map.
			{Args: []*core.Type{core.TMap, core.TList}, Impl: core.Go(loadHandler), Returns: []*core.Type{core.TMap}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(loadRecordHandler), Returns: []*core.Type{core.TMap}, BarrierPos: -1},
		},
	},

	// ---- update ----
	{
		Name: "update",

		Signatures: []core.Signature{
			// Entity / API forms return whatever the SDK yields (convertResultItem): Any.
			{Args: []*core.Type{core.TMap, core.TResourceEntity}, Impl: core.Go(updateEntityOptsHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TResourceEntity}, Impl: core.Go(updateEntityHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(updateAPIOptsHandler), Patterns: map[int]core.Value{1: apiPatternValue()}, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap}, Impl: core.Go(updateAPIHandler), Patterns: map[int]core.Value{0: apiPatternValue()}, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			// Table / record forms always build a NewList.
			{Args: []*core.Type{core.TMap, core.TList}, Impl: core.Go(updateHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(updateRecordHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
		},
	},

	// ---- remove ----
	{
		Name: "remove",

		Signatures: []core.Signature{
			// Entity / API forms return whatever the SDK yields (convertResultItem): Any.
			{Args: []*core.Type{core.TMap, core.TResourceEntity}, Impl: core.Go(removeEntityOptsHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TResourceEntity}, Impl: core.Go(removeEntityHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(removeAPIOptsHandler), Patterns: map[int]core.Value{1: apiPatternValue()}, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap}, Impl: core.Go(removeAPIHandler), Patterns: map[int]core.Value{0: apiPatternValue()}, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			// Table / record forms always build a NewList.
			{Args: []*core.Type{core.TMap, core.TList}, Impl: core.Go(removeHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TMap, core.TMap}, Impl: core.Go(removeRecordHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
		},
	},
}

// apiPatternValue returns the pattern map {kind:"api"} used by signature
// matching to discriminate API maps from plain maps.
func apiPatternValue() core.Value {
	apiPattern := core.NewOrderedMap()
	apiPattern.Set("kind", core.NewString("api"))
	return core.NewMap(apiPattern)
}
