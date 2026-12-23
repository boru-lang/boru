package net

// The module's capability slots. A host fills the identities on the
// registry its programs run on (SetHostClientIdents,
// RegisterClientIdentity); the transports are a cache ResolveTransport
// keeps on the registry a word runs on.
const (
	// CapClientIdents holds the client TLS identities a fetch, a connect
	// or a listen presents by name: a map[string]capabilities.ClientIdentity.
	CapClientIdents = "engine.clientidents"
	// CapHTTPTransports holds the HTTP transports built for TLS profiles:
	// a *transportCache, one transport per profile, behind a lock of its
	// own because the program's forks share it.
	CapHTTPTransports = "engine.httptransports"
)
