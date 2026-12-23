package sdk

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// The "direct" word is one of APINatives (api_natives.go).
//
// directAPIHandler handles direct with {kind:"api", spec:String, path:String, method:String, ...}.
// It calls SDK.Direct() and returns the result as a map with ok, status, headers, data.
func directAPIHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	apiMap, _ := core.AsMap(args[0])

	sdkInst, _, err := getSDK(apiMap, "direct", r)
	if err != nil {
		return nil, err
	}

	fetchargs, err := buildFetchArgs(apiMap, "direct")
	if err != nil {
		return nil, err
	}

	result, err := sdkInst.Direct(fetchargs)
	if err != nil {
		return nil, sdkOpErr(err, "direct")
	}
	// udk answers a request it could not make up as a result, not an
	// error ({ok:false err:<error>}): that is the word's failure, not a
	// value the program can hold.
	if failed, ok := result["err"].(error); ok {
		return nil, fmt.Errorf("direct: %w", failed)
	}

	v, err := pure.AnyToValueExact(result)
	if err != nil {
		return nil, fmt.Errorf("direct: converting result: %w", err)
	}

	return []core.Value{v}, nil
}
