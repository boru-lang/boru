package sdk

import (
	core "github.com/boru-lang/boru/core/go"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	udk "github.com/voxgig/udk/go"
)

// Install installs the entity words: list, create, load, update and
// remove. The set is installed once per registry (core's Install), under
// "praxis/sdk".
func Install(r *core.Registry) error {
	return r.Install("praxis/sdk", func(r *core.Registry) error {
		for _, n := range natives {
			r.RegisterNativeFunc(n)
		}
		return nil
	})
}

// NetWords is prepare and direct as words a host adds to boru:net after
// fetch, with what `describe` shows of them: net.ModuleWith(NetWords())
// is boru:net with the API words.
func NetWords() netmod.HostWords {
	return netmod.HostWords{
		Natives: APINatives,
		Docs: map[string]string{
			"prepare": "Build a request from an API descriptor without sending.",
			"direct":  "Build and send a request against an API descriptor.",
		},
		Examples: map[string][]string{
			"prepare": {
				`def api {kind: "api" spec: openapi-doc}`,
				`def req (Net.prepare api {op: "listOrders" params: {limit: 10}})`,
				`req.url                                                 ;# inspect before sending`,
			},
			"direct": {
				`def api {kind: "api" spec: openapi-doc}`,
				`Net.direct api {op: "listOrders" params: {limit: 10}}    ;# prepare + send in one step`,
			},
		},
	}
}

// SetRegistry makes path where the SDKs the words make on r find their
// models: the model of the spec a word names is <path>/local/<spec>.json,
// read through the run's file operations. An empty path is the current
// directory. It gives r the SDK manager (core.Registry's Manager slot)
// the SDKs are made from; until a host calls it, the words make no SDK.
func SetRegistry(r *core.Registry, path string) {
	r.Manager = udk.NewUniversalManager(map[string]any{"registry": path})
}

// SetSDK plants s as r's SDK for spec, which the words then use for that
// spec in place of one they would make (a udk SDK in test mode, with mock
// data, say). Name spec as a descriptor names it, without ".json". s must
// have the Entity, Prepare and Direct methods of udk's UniversalSDK; the
// words pass over anything else, as if nothing were planted. The SDK is
// the host's: it reads its model and sends its requests however the host
// built it, past the run's file and network policy and its context. A
// fork of r starts with no SDKs, so a planted one is r's alone.
func SetSDK(r *core.Registry, spec string, s any) {
	r.SDKCache[spec] = s
}
