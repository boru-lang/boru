package sdk

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// The "prepare" word is one of APINatives (api_natives.go). This file
// keeps both the prepare handler and the shared buildFetchArgs helper
// used by direct.go.
//
// prepareAPIHandler handles prepare with {kind:"api", spec:String, path:String, method:String, ...}.
// It calls SDK.Prepare() and returns the fetch definition as a map.
func prepareAPIHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap, _ := core.AsMap(args[0])

	sdkInst, _, err := getSDK(apiMap, "prepare", r)
	if err != nil {
		return nil, err
	}

	fetchargs, err := buildFetchArgs(apiMap, "prepare")
	if err != nil {
		return nil, err
	}

	fetchdef, err := sdkInst.Prepare(fetchargs)
	if err != nil {
		return nil, sdkOpErr(err, "prepare")
	}

	v, err := pure.AnyToValueExact(fetchdef)
	if err != nil {
		return nil, fmt.Errorf("prepare: converting result: %w", err)
	}

	return []core.Value{v}, nil
}

// buildFetchArgs extracts fetch arguments (path, method, headers, body, params, query)
// from an API options map, excluding the kind/spec/entity control fields.
// The arguments are what the SDK word op sends, so one nested past
// core.MaxValueDepth is refused rather than sent with a marker in it.
func buildFetchArgs(apiMap core.ReadMap, op string) (map[string]any, error) {
	out := make(map[string]any)
	for _, key := range apiMap.Keys() {
		switch key {
		case "kind", "spec", "entity":
			continue
		default:
			v, _ := apiMap.Get(key)
			arg, err := pure.ValueToAnyStrict(v, op)
			if err != nil {
				return nil, err
			}
			out[key] = arg
		}
	}
	return out, nil
}
