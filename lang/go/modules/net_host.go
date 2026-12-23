package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	pure "github.com/boru-lang/boru/pure/go"
)

// netModule is boru:net as the language offers it (praxis's,
// praxis/go/modules/net), with the API words after fetch: prepare, which
// builds a request from an API descriptor without sending it, and direct,
// which builds and sends it. Their handlers reach the host's API SDK
// (native.APINatives), which the module does not link; their summaries
// and examples come with them.
func netModule() pure.NativeModule {
	return netmod.ModuleWith(netmod.HostWords{
		Natives: native.APINatives,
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
	})
}
