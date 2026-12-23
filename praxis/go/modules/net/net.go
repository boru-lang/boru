// Package net is boru:net, a program's network: Net.fetch, an HTTP request
// whose answer is a Response, with the Fetch, Request and Response types
// and the accessor overloads an import gives the bare dot, get, dotr, getr
// and has; the sockets (listen, accept, connect-raw, serve-raw, recv,
// recv-bytes, recv-until, send-bytes, shutdown, close, peer, peer-cert and
// addr, over the Socket and Listener handles); and the codecs that put a
// Service on the wire (listen with a codec, connect, and the built-in
// lines, json-lines and http codecs). A fetch, a connect and a listen
// speak TLS on a profile their options name (ParseTLSOpts,
// ParseServerTLSOpts).
//
// It is praxis's, not pure's (design/CLI-BASE-LAYER.0.md §3.3): its words
// reach the network, each through the capability its host installed on
// the registry a word runs on (praxis.EffectiveHTTPOps: the host's HTTP
// transport under its policy), and answer to the host's policy (its
// network scope), refusing what it denies before a packet is sent.
//
// The package owns two slots of its own (slots.go): the client TLS
// identities a host registers by name ([SetHostClientIdents],
// [RegisterClientIdentity]), which a program can name but never create,
// and the cache of HTTP transports built for the TLS profiles a registry's
// programs ask for ([ResolveTransport]).
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(net.Module())
//
// after which `import "boru:net"` binds Net and gives the bare accessors
// their Fetch overloads. [ModuleWith] adds words of the host's own after
// fetch: the language adds prepare and direct, which build a request from
// an API descriptor and send it through the host's API SDK, a dependency
// of the language's and not of this module's. A registry builds the
// module at its first import, over a home registry of its own that holds
// the module's words and nothing else (pure.ModuleHome), with the Fetch
// types minted there from the importing registry's counter. Its words run
// on the registry of the program that calls them, so a fetch reaches that
// registry's policy and transport, and a handler a server runs sees the
// words of the program that wrote it.
package net

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// owner is the module's reference: the mint owner of its home.
const owner = "boru:net"

// newHome makes the module's home: a registry that holds the given
// natives and nothing else. A variable so a test can make it fail
// (design/TEST-SEAMS.10.md).
var newHome = pure.ModuleHome

// HostWords are words a host adds to boru:net after fetch, with what
// `describe` shows of them.
type HostWords struct {
	// Natives answers the words, afresh for each build of the module.
	Natives func() []core.NativeFunc
	// Docs is each word's one-line summary, by name.
	Docs map[string]string
	// Examples is each word's examples, by name: the lines `describe`
	// shows under "Examples:", as a user would type them.
	Examples map[string][]string
}

// Module returns boru:net.
func Module() pure.NativeModule { return ModuleWith(HostWords{}) }

// ModuleWith returns boru:net with the host's words after fetch, and their
// docs and examples beside the module's. The language adds prepare and
// direct (lang/go/modules). The zero HostWords adds none, as Module.
func ModuleWith(host HostWords) pure.NativeModule {
	d, ex := docs(), examples()
	for name, doc := range host.Docs {
		d[name] = doc
	}
	for name, lines := range host.Examples {
		ex[name] = lines
	}
	return pure.NativeModule{
		Name: "net",
		Build: func(parent *core.Registry) (core.ModuleDesc, error) {
			return build(parent, host.Natives)
		},
		Docs:     d,
		Examples: ex,
	}
}

// build makes boru:net for parent, with the words hostNatives answers
// after fetch.
func build(parent *core.Registry, hostNatives func() []core.NativeFunc) (core.ModuleDesc, error) {
	home, err := newHome(owner)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	// Response values escape to the importer, so the Fetch-family mints
	// draw IDs from the importing tree's counter. The home stamps this
	// module's provenance onto the types it mints, which is load-bearing:
	// a word extension may only be anchored on a nominal type the
	// extending scope OWNS (requireOwnedAnchor), so without it the
	// accessor overloads below are refused with extend_owner.
	home.Types.AdoptSeqFrom(parent.Types)
	ft := MintFetchTypes(home)
	ns := FetchNatives(ft)
	if hostNatives != nil {
		ns = append(ns, hostNatives()...)
	}
	ns = append(ns, socketNatives()...) // Tier-1 sockets (socket.go)
	ns = append(ns, codecNatives()...)  // Tier-2 codecs + listen/connect (codec.go)
	if err := pure.RegisterNatives(home, ns...); err != nil {
		return core.ModuleDesc{}, err
	}

	exports := pure.WrapNatives(ns, home)
	// The module-owned Fetch types, exported as type literals —
	// `resp is Net.Response` — mirroring IO.StreamKind.
	exports.Set("Fetch", core.NewTypeLiteral(ft.Fetch))
	exports.Set("Request", core.NewTypeLiteral(ft.Request))
	exports.Set("Response", core.NewTypeLiteral(ft.Response))
	// The global socket handle types, as literals for `x is Net.Socket`.
	exports.Set("Socket", core.NewTypeLiteral(TSocket))
	exports.Set("Listener", core.NewTypeLiteral(TListener))
	// Accessor overloads, exported as WORD EXTENSIONS: import transplants
	// them onto the importer's bare dot/get/dotr/getr/has so a Response
	// answers `.status` directly. Same mechanism boru:matrix-util uses for
	// add/sub/mul, anchored on this import's minted Fetch type.
	for _, ext := range FetchAccessorExtensions(ft) {
		exports.Set(ext.Extends, core.NewFunction(ext))
	}
	// Built-in codec values (plain {decode encode} maps whose functions
	// carry Go handlers): `listen {tcp: 8080 codec: Net.http} svc`.
	exports.Set("lines", makeLinesCodec())
	exports.Set("json-lines", makeJSONLinesCodec())
	exports.Set("http", makeHTTPCodec())

	return pure.NativeDesc(parent, "Net", home, exports), nil
}
