package modules

import (
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	sdk "github.com/boru-lang/boru/praxis/sdk/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// netModule is boru:net as the language offers it (praxis's,
// praxis/go/modules/net), with the API words after fetch: prepare, which
// builds a request from an API descriptor without sending it, and direct,
// which builds and sends it. Their handlers reach the SDKs
// (praxis/sdk/go), which the module does not link; their summaries and
// examples come with them (sdk.NetWords).
func netModule() pure.NativeModule {
	return netmod.ModuleWith(sdk.NetWords())
}
