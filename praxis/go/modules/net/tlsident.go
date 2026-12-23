package net

import (
	"crypto/tls"
	"net/http"
	"sync"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// HostClientIdents returns the registry's client-identity registry, or
// nil when the host registered none.
func HostClientIdents(r *core.Registry) map[string]capabilities.ClientIdentity {
	ids, _, _ := core.Cap[map[string]capabilities.ClientIdentity](r, CapClientIdents)
	return ids
}

// SetHostClientIdents installs the whole identity map. When the policy
// uninstalls the network scope the slot is removed — unlike the
// transport (which is not itself an authority), a client identity IS a
// credential, so a profile that disables networking must not leave one
// reachable.
func SetHostClientIdents(r *core.Registry, ids map[string]capabilities.ClientIdentity) {
	if r == nil {
		return
	}
	if pol := praxis.HostPolicy(r); pol != nil && !pol.Installed("network") {
		_, _ = r.Capabilities.Delete(CapClientIdents)
		return
	}
	_ = r.Capabilities.Set(CapClientIdents, ids)
}

// RegisterClientIdentity adds one named identity, creating the map on
// first use — the same lazy shape RegisterFormat uses.
func RegisterClientIdentity(r *core.Registry, name string, id capabilities.ClientIdentity) {
	if r == nil || name == "" || id == nil {
		return
	}
	ids := HostClientIdents(r)
	if ids == nil {
		ids = map[string]capabilities.ClientIdentity{}
	}
	ids[name] = id
	SetHostClientIdents(r, ids)
}

// resolveIdentity looks up the identity a profile names. An unknown
// name is an error rather than a silent "no certificate": a program
// that asked to authenticate and silently did not would fail later,
// somewhere less obvious, as an opaque server-side rejection.
func resolveIdentity(r *core.Registry, p capabilities.TLSProfile, word string) (capabilities.ClientIdentity, error) {
	if p.Identity == "" {
		return nil, nil
	}
	id, ok := HostClientIdents(r)[p.Identity]
	if !ok || id == nil {
		return nil, r.BoruErrorHint("net_error",
			word+`: tls: no client identity named "`+p.Identity+`" is registered`, word,
			"the host registers identities with (*Boru).RegisterClientIdentity; "+
				"boru source can name one but cannot create one")
	}
	return id, nil
}

// TLSConfigForProfile resolves the profile's identity against r and
// builds the crypto/tls configuration. It is the seam the raw-socket
// words use: they need a *tls.Config rather than an http.RoundTripper,
// but must resolve identities and interpret options identically to
// fetch — so both go through one parser (ParseTLSOpts) and one config
// builder (capabilities.TLSConfigFor).
func TLSConfigForProfile(r *core.Registry, p capabilities.TLSProfile, word string) (*tls.Config, error) {
	id, err := resolveIdentity(r, p, word)
	if err != nil {
		return nil, err
	}
	return capabilities.TLSConfigFor(p, id)
}

// TLSServerConfigForProfile is the listen-side twin of
// TLSConfigForProfile: it resolves the named credential against r and
// builds the server configuration. The identity is REQUIRED here (a
// server with no certificate cannot handshake), so an unnamed or
// unregistered one is an error rather than "present none".
func TLSServerConfigForProfile(r *core.Registry, p capabilities.ServerTLSProfile, word string) (*tls.Config, error) {
	id, err := resolveIdentity(r, capabilities.TLSProfile{Identity: p.Identity}, word)
	if err != nil {
		return nil, err
	}
	return capabilities.TLSServerConfigFor(p, id)
}

// transportCacheMax bounds the per-registry profile→transport cache.
// The key space is guest-influenced (any CA PEM, any SNI), so an
// unbounded map is a slow leak in a long-lived server. Past the cap a
// transport is built per call: correctness is unaffected, only
// connection reuse for the overflow profiles.
const transportCacheMax = 64

// transportCache is a registry's profile→transport cache. It sits in the
// registry's capability store, which the program's forks share — a
// connection handler, a timer's body, an await branch — and any of them
// may fetch at once, so its map is behind a lock of its own (NUR563).
type transportCache struct {
	mu sync.Mutex
	m  map[capabilities.TLSProfile]http.RoundTripper
}

// get returns the transport cached for p, if any.
func (c *transportCache) get(p capabilities.TLSProfile) (http.RoundTripper, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rt, ok := c.m[p]
	return rt, ok
}

// put caches rt for p while the cache has room, and returns the transport
// to use: the one another fetch cached for p meanwhile, if it did, so a
// profile keeps one transport and its connections.
func (c *transportCache) put(p capabilities.TLSProfile, rt http.RoundTripper) http.RoundTripper {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cached, ok := c.m[p]; ok {
		return cached
	}
	if len(c.m) < transportCacheMax {
		c.m[p] = rt
	}
	return rt
}

// transportCacheOf returns r's transport cache, making it on first use:
// one cache however many forks fetch first at once (core.CapOrStore).
func transportCacheOf(r *core.Registry) *transportCache {
	c, _ := core.CapOrStore(r, CapHTTPTransports, func() *transportCache {
		return &transportCache{m: map[capabilities.TLSProfile]http.RoundTripper{}}
	})
	return c
}

// ResolveTransport resolves a profile to a transport, caching per
// REGISTRY rather than per process. The cache cannot be global: a
// profile names its identity, and two registries may bind the same name
// to different credentials, so a process-wide cache keyed on the
// profile would serve one registry's client certificate to another's
// request.
func ResolveTransport(r *core.Registry, p capabilities.TLSProfile, word string) (http.RoundTripper, error) {
	id, err := resolveIdentity(r, p, word)
	if err != nil {
		return nil, err
	}
	if r == nil {
		// The cache lives on the registry; without one there is nowhere
		// to put it. Handlers are reachable with a nil registry from
		// direct-call tests, so this returns the transport uncached
		// rather than dereferencing nil.
		return praxis.EffectiveHTTPOps(r).Transport(p, id)
	}
	cache := transportCacheOf(r)
	if rt, ok := cache.get(p); ok {
		return rt, nil
	}
	rt, err := praxis.EffectiveHTTPOps(r).Transport(p, id)
	if err != nil {
		return nil, err
	}
	return cache.put(p, rt), nil
}
