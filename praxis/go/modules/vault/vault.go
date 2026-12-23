// Package vault is boru:vault, a program's view of the host's secret
// vault: status, the secrets list, reveal, and the mutations the vault's
// own command line offers (add, update, remove and the rest), each a word
// whose op the host's backend executes; and identity, which hands a
// program an opaque handle to a vault-held TLS client credential that a
// connection's `tls: {identity: …}` accepts and nothing else reads.
//
// It is praxis's, not pure's (design/CLI-BASE-LAYER.0.md §3.3): the vault
// is the host's. The module holds the words — argument validation, policy
// gating and the conversion of each answer to a value — while storage,
// crypto, keyring and clipboard stay with the host, which registers a
// backend on a registry ([RegisterHost], with a [Spec] whose Do executes
// one operation). The words find it there when they run; with none
// registered, every word raises no_backend, the natural state of a test
// harness, of wasm and of CI. Each word answers to the host's policy (its
// vault scope) before the backend is asked.
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(vault.Module())
//
// after which `import "boru:vault"` binds Vault. A registry builds the
// module at its first import, over a home registry of its own that holds
// the module's words and nothing else (pure.ModuleHome). Its words run on
// the registry of the program that calls them, so they reach that
// registry's backend and policy. Linking the package also teaches boru:net
// the identity handle (net.TLSIdentityHandles).
package vault

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// The boru:vault module — the `Vault` namespace, the language-level bridge
// to the host's secret vault (design/VAULT-TUI-PORT.0.md §3).
//
// The module ships the WORDS — argument validation, policy gating, and
// value conversion — while the vault itself (storage, crypto, keyring,
// clipboard) stays host-side: a host injects a backend via
// RegisterHost, exactly as a terminal backend arrives through boru:tui's
// (praxis/go/modules/tui). With no backend registered every word raises
// `no_backend` — the natural state of the spec harness, wasm, and CI.
//
//	import "boru:vault"
//	Vault.status                       # {ok backend locked aliases …}
//	Vault.secrets                      # [{alias provider …} …]
//	Vault.reveal "stripe"              # the secret value (reveal-gated)
//	Vault.add {alias: "x" value: "k"}  # mutations mirror the vault CLI
//
// Error vocabulary: `vault_usage` (malformed arguments — checked BEFORE
// the backend lookup so the contract is pinnable headlessly),
// `no_backend` (no host registered), `vault` (a backend operation
// failed; the message carries the host's first line).
//
// The op strings handed to Spec.Do are the user-facing word names
// ("add", "reveal", …). Inner natives carry a `vault-` prefix to stay
// clear of same-named core words in the sub-registry (the boru:log
// rename pattern); the export keys are the clean spellings.

// Spec describes a host-provided vault backend. Do executes one
// vault operation: op is the word name, params the validated arguments
// (map-shaped args are flattened into params by key). The result may be
// nil (no-result ops), or any composition of string / bool / int /
// int64 / float64 / []any / map[string]any — vaultAnyToValue projects
// it onto boru values. Session state (active vault, cached passphrase)
// belongs to the host adapter, never to boru (VAULT-TUI-PORT.0.md §5.1).
type Spec struct {
	// Name identifies the backend in diagnostics ("cli", "fake", …).
	Name string
	// Do executes one vault operation. Required.
	Do func(op string, params map[string]any) (any, error)
}

// CapHost is the registry capability slot holding the host-registered
// vault backend. Per-registry — no process global. One backend per
// registry; a second registration errors.
//
// A language whose module bodies run on registries of their own names
// the slot among the slots a body inherits from its importer (lang's
// ModuleInheritedCaps), so a body resolves the same backend.
const CapHost = "engine.vault.host"

type vaultHostState struct {
	mu   sync.Mutex
	spec *Spec
}

func vaultHostStateFor(r *core.Registry, create bool) *vaultHostState {
	if s, ok, _ := core.Cap[*vaultHostState](r, CapHost); ok && s != nil {
		return s
	}
	if !create {
		return nil
	}
	s := &vaultHostState{}
	_ = r.Capabilities.Set(CapHost, s)
	return s
}

// RegisterHost installs a vault backend on reg — the embedder seam
// of design/VAULT-TUI-PORT.0.md §3.1. Registration may happen before or
// after the program imports "boru:vault": the words resolve the backend
// at dispatch time, not at module build.
func RegisterHost(reg *core.Registry, spec Spec) error {
	if spec.Name == "" {
		return fmt.Errorf("register vault backend: name must not be empty")
	}
	if spec.Do == nil {
		return fmt.Errorf("register vault backend %q: do must not be nil", spec.Name)
	}
	state := vaultHostStateFor(reg, true)
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.spec != nil {
		return fmt.Errorf("register vault backend %q: backend %q already registered", spec.Name, state.spec.Name)
	}
	state.spec = &spec
	return nil
}

func hostVaultSpec(r *core.Registry) *Spec {
	state := vaultHostStateFor(r, false)
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.spec
}

// ---- policy ----

// checkVaultPolicy gates one vault op behind the `vault` policy scope
// (ops: read / reveal / mutate / admin / clipboard — see
// policy.GlobalsFor for the global caps each touches). Mirrors
// checkTuiPolicy.
func checkVaultPolicy(r *core.Registry, word, op string) error {
	if r == nil {
		return nil
	}
	pol := praxis.HostPolicy(r)
	if pol == nil {
		return nil
	}
	args := policy.Args{}
	if !pol.Installed("vault") {
		return praxis.PolicyRefusal(r, word, &policy.Denied{
			Code:    policy.CodeCapabilityNotInstalled,
			Scope:   "vault",
			Op:      op,
			Profile: pol.Name(),
			Blame:   "vault.install=false",
			Args:    args,
		})
	}
	return praxis.PolicyRefusal(r, word, pol.Check("vault", op, args))
}

// ---- the op table ----

// vaultParam describes one positional argument of a vault word. A
// TMap-typed param is an option bag: its keys are flattened into the
// backend params, with req naming the keys that must be present as
// non-empty Strings. A TList-typed param must hold Strings.
type vaultParam struct {
	name string
	typ  *core.Type
	req  []string
}

// vaultOp describes one vault word: its user-facing name (= the
// Spec.Do op string and the export key), the policy op that gates
// it, its positional params, and its return type (nil = no result).
type vaultOp struct {
	name   string
	pol    string
	params []vaultParam
	ret    *core.Type
}

func vpStr(name string) []vaultParam {
	return []vaultParam{{name: name, typ: core.TString}}
}

func vpMap(name string, req ...string) []vaultParam {
	return []vaultParam{{name: name, typ: core.TMap, req: req}}
}

// vaultOps is the whole word surface (VAULT-TUI-PORT.0.md §3.2). Rows
// are data: adding a word is a row plus a docs.go line.
var vaultOps = []vaultOp{
	// session
	{name: "status", pol: "read", ret: core.TMap},
	{name: "needs-passphrase", pol: "read", ret: core.TBoolean},
	{name: "authed", pol: "read", ret: core.TBoolean},
	{name: "authenticate", pol: "read", params: vpStr("pass"), ret: core.TBoolean},
	{name: "status-text", pol: "read", ret: core.TString},
	{name: "providers-text", pol: "read", ret: core.TString},
	{name: "config-text", pol: "read", ret: core.TString},
	// secrets
	{name: "secrets", pol: "read", ret: core.TList},
	{name: "secret", pol: "read", params: vpStr("alias"), ret: core.TAny},
	{name: "reveal", pol: "reveal", params: vpStr("alias"), ret: core.TString},
	{name: "add", pol: "mutate", params: vpMap("spec", "alias", "value")},
	{name: "rotate", pol: "mutate", params: vpMap("spec", "alias", "value")},
	{name: "remove", pol: "mutate", params: vpStr("alias")},
	{name: "rename", pol: "mutate", params: vpMap("spec", "from", "to")},
	{name: "set-expiry", pol: "mutate", params: []vaultParam{
		{name: "alias", typ: core.TString}, {name: "when", typ: core.TString}}},
	{name: "clear-expiry", pol: "mutate", params: vpStr("alias")},
	{name: "recipes", pol: "read", params: vpStr("alias"), ret: core.TList},
	// access
	{name: "capabilities", pol: "read", ret: core.TMap},
	{name: "grant", pol: "mutate", params: vpMap("spec", "alias"), ret: core.TString},
	{name: "revoke", pol: "mutate", params: vpStr("id")},
	// passwords
	{name: "passwords", pol: "read", ret: core.TList},
	{name: "password-add", pol: "mutate", params: vpMap("spec", "name", "pass")},
	{name: "password-remove", pol: "mutate", params: vpStr("name")},
	{name: "password-revoke-temp", pol: "mutate"},
	{name: "temp-password-count", pol: "read", ret: core.TInteger},
	// maintenance
	{name: "verify", pol: "read", params: vpMap("opts"), ret: core.TMap},
	{name: "scan", pol: "read", params: []vaultParam{{name: "paths", typ: core.TList}}, ret: core.TString},
	{name: "history", pol: "read", ret: core.TString},
	{name: "restore", pol: "mutate", params: []vaultParam{{name: "generation", typ: core.TInteger}}},
	{name: "audit", pol: "read", params: vpMap("filters"), ret: core.TString},
	// settings
	{name: "config-set", pol: "mutate", params: []vaultParam{
		{name: "key", typ: core.TString}, {name: "value", typ: core.TString}}},
	{name: "config-unset", pol: "mutate", params: vpStr("key")},
	{name: "lock", pol: "mutate"},
	{name: "unlock", pol: "mutate"},
	{name: "locked", pol: "read", ret: core.TBoolean},
	{name: "prefs", pol: "read", ret: core.TMap},
	{name: "set-prefs", pol: "mutate", params: vpMap("prefs")},
	// multi-vault
	{name: "vaults", pol: "read", ret: core.TList},
	{name: "switch", pol: "admin", params: vpMap("spec", "folder")},
	{name: "create", pol: "admin", params: vpMap("spec", "folder", "backend")},
	{name: "set-default", pol: "admin"},
	{name: "prune-index", pol: "admin", params: vpMap("spec", "folder")},
	// misc
	{name: "copy", pol: "clipboard", params: vpStr("text"), ret: core.TString},
}

// vaultInnerName is the sub-registry spelling of a vault word — a
// `vault-` prefix keeps `add`, `remove`, `copy`, … clear of the
// same-named core words (the boru:log rename pattern).
func vaultInnerName(op string) string { return "vault-" + op }

func vaultUsage(r *core.Registry, word, msg string) error {
	return r.BoruError("vault_usage", word+": "+msg, word)
}

// vaultCollectParams validates one op's args against its param specs
// and builds the backend params map. Map-shaped args are flattened by
// key; required keys must be present as non-empty Strings. An option's
// value nested past core.MaxValueDepth, or one that holds itself, is
// refused (`evaluation_limit`): the backend is never handed the marker
// in its place.
func vaultCollectParams(op vaultOp, args []core.Value, r *core.Registry) (map[string]any, error) {
	params := map[string]any{}
	for i, p := range op.params {
		v := args[i]
		switch p.typ {
		case core.TString:
			s, err := v.AsConcreteString()
			if err != nil {
				return nil, vaultUsage(r, op.name, p.name+": must be a String")
			}
			params[p.name] = s
		case core.TInteger:
			n, err := v.AsConcreteInteger()
			if err != nil {
				return nil, vaultUsage(r, op.name, p.name+": must be an Integer")
			}
			params[p.name] = n
		case core.TList:
			lst, err := core.RequireConcreteList(v, op.name)
			if err != nil {
				return nil, vaultUsage(r, op.name, p.name+": must be a List")
			}
			items := make([]any, 0, lst.Len())
			for j := 0; j < lst.Len(); j++ {
				el := lst.Get(j)
				s, sErr := el.AsConcreteString()
				if sErr != nil {
					return nil, vaultUsage(r, op.name, p.name+": elements must be Strings")
				}
				items = append(items, s)
			}
			params[p.name] = items
		default: // core.TMap — the option bag
			mp, err := core.RequireConcreteMap(v, op.name)
			if err != nil {
				return nil, vaultUsage(r, op.name, p.name+": must be a Map")
			}
			for _, k := range p.req {
				rv, ok := mp.Get(k)
				if !ok {
					return nil, vaultUsage(r, op.name, k+": required")
				}
				s, sErr := rv.AsConcreteString()
				if sErr != nil || s == "" {
					return nil, vaultUsage(r, op.name, k+": must be a non-empty String")
				}
			}
			for _, k := range mp.Keys() {
				kv, _ := mp.Get(k)
				a, aErr := pure.ValueToAnyStrict(kv, op.name)
				if aErr != nil {
					return nil, aErr
				}
				params[k] = a
			}
		}
	}
	return params, nil
}

// vaultAnyToValue projects a backend result onto a boru value. Map keys
// are emitted in sorted order so results canon deterministically; an
// unrecognised shape degrades to its string form rather than erroring.
// What a slice or a map holds is a level below it, on the kernel's bound:
// the result is the word's answer, so one nested past core.MaxValueDepth,
// or a slice or a map that holds itself, is refused with
// `evaluation_limit`, word naming the op (NUR535).
func vaultAnyToValue(v any, word string) (core.Value, error) {
	var w core.ValueWalk
	out := vaultAnyOn(&w, v)
	if w.Over() {
		return core.Value{}, core.ValueTooDeep(word)
	}
	return out, nil
}

// vaultAnyOn is vaultAnyToValue on the walk w. A walk that is over converts
// no more members.
func vaultAnyOn(w *core.ValueWalk, v any) core.Value {
	switch val := v.(type) {
	case nil:
		return core.NewTypeLiteral(core.TNone)
	case bool:
		return core.NewBoolean(val)
	case string:
		return core.NewString(val)
	case int:
		return core.NewInteger(int64(val))
	case int64:
		return core.NewInteger(val)
	case float64:
		return core.NewFloat(val)
	case []any:
		items := make([]core.Value, 0, len(val))
		for _, it := range val {
			if !w.Enter() {
				break
			}
			items = append(items, vaultAnyOn(w, it))
			w.Leave()
		}
		return core.NewList(items)
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		om := core.NewOrderedMap()
		for _, k := range keys {
			if !w.Enter() {
				break
			}
			om.Set(k, vaultAnyOn(w, val[k]))
			w.Leave()
		}
		return core.NewMap(om)
	default:
		return core.NewString(fmt.Sprint(val))
	}
}

// makeVaultHandler builds the one generic handler an op's native
// delegates to: policy → usage validation → backend lookup → Do →
// result conversion. Validation precedes the backend lookup so the
// usage contract is pinnable with no host registered
// (lang/spec/module-vault.tsv).
func makeVaultHandler(op vaultOp) func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		if err := checkVaultPolicy(r, op.name, op.pol); err != nil {
			return nil, err
		}
		params, err := vaultCollectParams(op, args, r)
		if err != nil {
			return nil, err
		}
		spec := hostVaultSpec(r)
		if spec == nil {
			return nil, r.BoruError("no_backend", op.name+": no vault backend registered", op.name)
		}
		res, doErr := spec.Do(op.name, params)
		if doErr != nil {
			return nil, r.BoruError("vault", op.name+": "+firstLine(doErr.Error()), op.name)
		}
		if op.ret == nil {
			return nil, nil
		}
		out, cErr := vaultAnyToValue(res, op.name)
		if cErr != nil {
			return nil, cErr
		}
		return []core.Value{out}, nil
	}
}

// firstLine trims a backend error to its first line — adapter failures
// can carry multi-line CLI output, and the status line wants one.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func vaultNoReturns(_ []core.Value, _ *core.Registry) []core.Value { return nil }

// vaultDeclaredReturns is the check-mode residual a vault op's declared
// Returns would have produced on its own — one fresh carrier of ret, and
// a declared Any riding DYNAMIC (the declaredReturnCarriers default arm's
// rule: a strict Any carrier conforms to no typed slot and would poison
// every downstream consumer). Attaching a ReturnsFn replaces Returns
// entirely, so the mirror has to hand this back verbatim.
func vaultDeclaredReturns(ret *core.Type) core.ReturnsFunc {
	if ret == nil {
		return vaultNoReturns
	}
	return func(_ []core.Value, _ *core.Registry) []core.Value {
		c := core.NewCarrier(ret)
		if ret.Equal(core.TAny) {
			core.SetDynamic(&c, true)
		}
		return []core.Value{c}
	}
}

// argsMatchDeclared reports whether every operand conforms to the type
// its signature position declares.
//
// A ReturnsFn is not reached only through a plain signature match: the
// union-combo expansion (carrier.go) also invokes it per ALTERNATIVE, and
// an alternative that does not inhabit the declared slot would otherwise
// reach a validator that reports "must be a Map" for an operand the run
// never routes here at all. This is the overload rule the dynamic-operand
// decline already states, applied to the shape rather than the modality.
func argsMatchDeclared(args []core.Value, declared []*core.Type) bool {
	if len(args) != len(declared) {
		return false
	}
	for i, a := range args {
		if a.Parent() == nil || !a.Parent().ConformsTo(declared[i]) {
			return false
		}
	}
	return true
}

// vaultUsageMirror is the concrete-gated mirror of one vault word's
// usage contract. It runs makeVaultHandler's own PURE PREFIX — the
// policy gate, then vaultCollectParams — in the handler's declared
// order, so the diagnostic carries the byte-identical code and detail
// the runtime raises.
//
// The policy gate is consulted but its compile failure is NOT reported: when the
// policy denies the op the runtime never reaches the usage validation,
// so claiming a usage defect there would name the wrong error. Declining
// keeps the mirror's rule exact — it fires only where the run does.
func vaultUsageMirror(op vaultOp, base core.ReturnsFunc) core.ReturnsFunc {
	declared := make([]*core.Type, len(op.params))
	for i, p := range op.params {
		declared[i] = p.typ
	}
	return check.MirrorReturns(op.name, check.DeepKnownArgs(len(op.params)),
		func(args []core.Value, r *core.Registry) error {
			if !argsMatchDeclared(args, declared) {
				return nil
			}
			if polErr := checkVaultPolicy(r, op.name, op.pol); polErr != nil {
				return nil
			}
			_, err := vaultCollectParams(op, args, r)
			return err
		}, base)
}

// vaultNatives derives the sub-registry natives from the op table: one
// single-signature native per op, all-forward (BarrierPos -1 — the
// module-wrapper dispatch rule).
func vaultNatives() []core.NativeFunc {
	T := func(ts ...*core.Type) []*core.Type { return ts }
	out := make([]core.NativeFunc, 0, len(vaultOps))
	for _, op := range vaultOps {
		argTypes := make([]*core.Type, len(op.params))
		for i, p := range op.params {
			argTypes[i] = p.typ
		}
		sig := core.Signature{
			Args:       argTypes,
			Impl:       core.Go(makeVaultHandler(op)),
			BarrierPos: -1,
		}
		if op.ret != nil {
			sig.Returns = T(op.ret)
		} else {
			sig.Returns = T()
			sig.ReturnsFn = vaultNoReturns
		}
		// A word with no positional args has no usage contract to model —
		// vaultCollectParams over an empty param list cannot fail — so only
		// the arg-taking words carry the mirror.
		if len(op.params) > 0 {
			sig.ReturnsFn = vaultUsageMirror(op, vaultDeclaredReturns(op.ret))
		}
		out = append(out, core.NativeFunc{
			Name:       vaultInnerName(op.name),
			Signatures: []core.Signature{sig},
		})
	}
	// `identity` is not a generic Do-dispatch word: it mints an opaque
	// credential handle rather than projecting a vault result onto a
	// boru value, so it carries its own handler (identity.go).
	out = append(out, core.NativeFunc{
		Name: vaultInnerName("identity"),
		Signatures: []core.Signature{{
			Args:       T(core.TString),
			Impl:       core.Go(vaultIdentityHandler),
			Returns:    T(TVaultIdentity),
			ReturnsFn:  vaultIdentityMirror(),
			BarrierPos: -1,
		}},
	})
	return out
}

// owner is the module's reference: the mint owner of its home.
const owner = "boru:vault"

// newHome makes the module's home: a registry that holds the given
// natives and nothing else. A variable so a test can make it fail
// (design/TEST-SEAMS.10.md).
var newHome = pure.ModuleHome

// Module returns boru:vault.
func Module() pure.NativeModule {
	return pure.NativeModule{Name: "vault", Build: build, Docs: docs(), Examples: examples()}
}

// build makes boru:vault for parent: the op-table words in a home of
// their own behind trivial-delegation wrappers, exported under their
// clean spellings.
func build(parent *core.Registry) (core.ModuleDesc, error) {
	natives := vaultNatives()
	home, err := newHome(owner, natives...)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	exports := core.NewOrderedMap()
	for _, n := range natives {
		exports.Set(strings.TrimPrefix(n.Name, "vault-"), pure.WrapNative(n, home))
	}
	return pure.NativeDesc(parent, "Vault", home, exports), nil
}
