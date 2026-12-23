package sdk

import (
	udk "github.com/voxgig/udk/go"
)

// sdkClient is the narrow surface the API-word handlers (create / load /
// list / update / remove / prepare / direct) consume from an SDK (seam
// shape 3, design/TEST-SEAMS.10.md). The SDKs getSDK (sdk_helper.go)
// makes are *boundSDK (sdk_bound.go); *udk.UniversalSDK satisfies it
// structurally, for an SDK a host plants with SetSDK; tests plant a fake
// the same way, which getSDK consults before making one.
type sdkClient interface {
	Entity(name string, entopts map[string]any) udk.UniversalEntity
	Prepare(fetchargs map[string]any) (map[string]any, error)
	Direct(fetchargs map[string]any) (map[string]any, error)
}
