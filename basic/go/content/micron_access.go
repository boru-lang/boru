package content

// Property access for the Micron family (the structured scalars).
//
// Microns are object-like scalars: `get`/`dot` read their named
// properties (primary fields plus the derived address/href/parts/abs —
// MicronProperty owns the property table), `getr`/`dotr` are the strict
// twins (a miss errors instead of reading none), `has` answers presence,
// and `set` and `del` are EXPLICIT errors — Microns are immutable, and the
// erroring signature pins a clear message where sig-absence would give an
// opaque dispatch failure.

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// micronAccessNatives are the storage and accessor words' rows for a
// Micron receiver, which Install adds with the Micron family's Ideal. The
// words are pure's (pure.InstallStorage, pure.InstallAccessor); a Micron's
// properties are its content kind's, so its rows are this package's,
// beside the other receivers' by the append rule: no Micron row ties with
// another receiver's, so the words keep one order whichever set installs
// first. As with the other receivers, get, getr and has evaluate their
// key, and dot and dotr take a bare word as a literal field name.
var micronAccessNatives = []core.NativeFunc{
	{
		Name: "set",
		Signatures: []core.Signature{
			// isInertConst's MicronPayload arm relies on this staying an
			// error.
			{
				Args:      []*Type{TString, core.TAny, TMicron},
				Impl:      core.Go(setMicronHandler),
				Returns:   []*Type{},
				ReturnsFn: setMicronReturns, BarrierPos: -1,
			},
			{
				Args:      []*Type{core.TAtom, core.TAny, TMicron},
				QuoteArgs: map[int]bool{0: true},
				Impl:      core.Go(setMicronHandler),
				Returns:   []*Type{},
				ReturnsFn: setMicronReturns, BarrierPos: -1,
			},
		},
	},
	{
		Name: "del",
		Signatures: []core.Signature{
			{
				Args:      []*Type{TString, TMicron},
				Impl:      core.Go(delMicronHandler),
				Returns:   []*Type{},
				ReturnsFn: delMicronReturns, BarrierPos: -1,
			},
			{
				Args:      []*Type{core.TAtom, TMicron},
				QuoteArgs: map[int]bool{0: true},
				Impl:      core.Go(delMicronHandler),
				Returns:   []*Type{},
				ReturnsFn: delMicronReturns, BarrierPos: -1,
			},
		},
	},
	{
		Name: "get",
		Signatures: []core.Signature{
			{Args: []*Type{core.TAtom, TMicron}, BarrierPos: 1, Impl: core.Go(getMicronHandler), ReturnsFn: getMicronReturns},
			{Args: []*Type{TString, TMicron}, BarrierPos: 1, Impl: core.Go(getMicronHandler), ReturnsFn: getMicronReturns},
		},
	},
	{
		Name: "dot",
		Signatures: []core.Signature{
			{Args: []*Type{core.TAtom, TMicron}, QuoteArgs: map[int]bool{0: true}, BarrierPos: 1, Impl: core.Go(getMicronHandler), ReturnsFn: getMicronReturns},
			{Args: []*Type{TString, TMicron}, BarrierPos: 1, Impl: core.Go(getMicronHandler), ReturnsFn: getMicronReturns},
		},
	},
	{
		Name: "getr",
		Signatures: []core.Signature{
			{Args: []*Type{core.TAtom, TMicron}, BarrierPos: 1, Impl: core.Go(getrMicronHandler), ReturnsFn: getrMicronReturns},
			{Args: []*Type{TString, TMicron}, BarrierPos: 1, Impl: core.Go(getrMicronHandler), ReturnsFn: getrMicronReturns},
		},
	},
	{
		Name: "dotr",
		Signatures: []core.Signature{
			{Args: []*Type{core.TAtom, TMicron}, QuoteArgs: map[int]bool{0: true}, BarrierPos: 1, Impl: core.Go(getrMicronHandler), ReturnsFn: getrMicronReturns},
			{Args: []*Type{TString, TMicron}, BarrierPos: 1, Impl: core.Go(getrMicronHandler), ReturnsFn: getrMicronReturns},
		},
	},
	{
		// The derived properties (address/href/parts/abs) are present,
		// and an absent optional Urlon field (port) answers false.
		Name: "has",
		Signatures: []core.Signature{
			{Args: []*Type{core.TAtom, TMicron}, BarrierPos: 1, Impl: core.Go(hasMicronHandler), Returns: []*Type{core.TBoolean}},
			{Args: []*Type{TString, TMicron}, BarrierPos: 1, Impl: core.Go(hasMicronHandler), Returns: []*Type{core.TBoolean}},
		},
	},
}

func getMicronHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	key := args[0]
	recv := args[1]
	if !IsConcrete(&recv) {
		return nil, r.BoruError("get_error", "get: cannot access property on type literal", "get")
	}
	if val, ok := MicronProperty(recv, core.GetKey(key)); ok {
		return []Value{val}, nil
	}
	// Total read: an absent property (unknown key, or an optional
	// field like an Urlon's port that this instance doesn't carry)
	// reads none, like a map miss.
	return []Value{NewTypeLiteral(core.TNone)}, nil
}

func getrMicronHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	key := args[0]
	recv := args[1]
	if !IsConcrete(&recv) {
		return nil, r.BoruError("getr_error", "getr: cannot access property on type literal", "getr")
	}
	k := core.GetKey(key)
	if val, ok := MicronProperty(recv, k); ok {
		return []Value{val}, nil
	}
	return nil, r.BoruError("not_found",
		fmt.Sprintf("getr: %s has no property %q", recv.Parent().Name(), k), "getr")
}

func hasMicronHandler(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
	recv := args[1]
	if !IsConcrete(&recv) {
		return []Value{NewBoolean(false)}, nil
	}
	_, ok := MicronProperty(recv, core.GetKey(args[0]))
	return []Value{NewBoolean(ok)}, nil
}

// setMicronHandler is the D7 immutability contract: an explicit
// erroring signature, chosen over sig-absence so the paired negative
// spec rows pin a specific message.
func setMicronHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	return nil, r.BoruError("type_error", setMicronDetail(args), "set")
}

func setMicronDetail(args []Value) string {
	kind := "Micron"
	if len(args) == 3 && args[2].Parent() != nil {
		kind = args[2].Parent().Leaf()
	}
	return fmt.Sprintf("set: %s values are immutable — construct a new one with make", kind)
}

// setMicronReturns is the check-mode mirror of the always-erroring
// handler: a set whose receiver is statically Micron-typed is a
// GUARANTEED runtime error, so the checker flags it with the same
// message.
func setMicronReturns(args []Value, r *Registry) []Value {
	if r != nil && r.Check.IsActive() && len(args) == 3 {
		core.CheckAddUniqueDiagnostic(r, "type_error", setMicronDetail(args), "set", args[0].Pos())
	}
	return []Value{}
}

// delMicronHandler is setMicronHandler's twin: a Micron is immutable, so
// removing a property is declined for the same reason writing one is, and
// by the same mechanism — an explicit erroring signature rather than
// sig-absence, so the negative spec rows can pin the message.
func delMicronHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	return nil, r.BoruError("type_error", delMicronDetail(args), "del")
}

func delMicronDetail(args []Value) string {
	kind := "Micron"
	if len(args) == 2 && args[1].Parent() != nil {
		kind = args[1].Parent().Leaf()
	}
	return fmt.Sprintf("del: %s values are immutable — construct a new one with make", kind)
}

// delMicronReturns is the check-mode mirror of the always-erroring
// handler, mirroring setMicronReturns.
func delMicronReturns(args []Value, r *Registry) []Value {
	if r != nil && r.Check.IsActive() && len(args) == 2 {
		core.CheckAddUniqueDiagnostic(r, "type_error", delMicronDetail(args), "del", args[0].Pos())
	}
	return []Value{}
}

// getrMicronReturns is getMicronReturns plus the strict-read contract:
// a statically-known miss — a concrete key that no property of the
// receiver's (known) kind can answer — is a guaranteed runtime
// not_found, so the checker flags it. Optional per-instance fields
// (an Urlon's port) narrow to dynamic in getMicronReturns and are
// never flagged.
func getrMicronReturns(args []Value, r *Registry) []Value {
	out := getMicronReturns(args, r)
	if r != nil && r.Check.IsActive() && len(args) == 2 && IsConcrete(&args[0]) &&
		len(out) == 1 && out[0].Carrier() && !core.IsDynamic(&out[0]) && out[0].Parent() != nil && out[0].Parent().Equal(core.TNone) {
		kind := "Micron"
		if args[1].Parent() != nil {
			kind = args[1].Parent().Leaf()
		}
		core.CheckAddUniqueDiagnostic(r, "not_found",
			fmt.Sprintf("getr: %s has no property %q", kind, core.GetKey(args[0])), "getr", args[0].Pos())
	}
	return out
}

// getMicronReturns is the check-mode narrowing for Micron property
// reads (modeled on getObjectReturns). A concrete receiver answers
// precisely from the instance itself; a carrier receiver narrows from
// the static per-kind field tables (user kinds from their schema via
// content.MicronSchemaFor). Optional Urlon fields (port/path/query/
// fragment) are per-instance, so a carrier read of those stays
// dynamic.
func getMicronReturns(args []Value, r *Registry) []Value {
	dyn := []Value{core.NewDynamicCarrier(core.TAny)}
	if len(args) != 2 || !IsConcrete(&args[0]) || args[1].Parent() == nil {
		return dyn
	}
	recv := args[1]
	key := core.GetKey(args[0])
	if IsConcrete(&recv) {
		if val, ok := MicronProperty(recv, key); ok {
			if ft := core.ValueType(val); ft != nil {
				return []Value{core.NewCarrier(ft)}
			}
			return dyn //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		}
		return []Value{core.NewCarrier(core.TNone)}
	}
	t := recv.Parent()
	switch {
	case t.ConformsTo(TPathon):
		switch key {
		case "parts":
			return []Value{core.NewCarrierTypedList(TString)}
		case "abs":
			return []Value{core.NewCarrier(core.TBoolean)}
		case "volume":
			// The Windows drive/UNC root, or "" for a POSIX path.
			return []Value{core.NewCarrier(TString)}
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TEmailon):
		switch key {
		case "user", "host", "address":
			return []Value{core.NewCarrier(TString)}
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TUrlon):
		switch key {
		case "scheme", "host", "href":
			return []Value{core.NewCarrier(TString)}
		case "port", "path", "query", "fragment":
			// Present-or-absent per instance — String/Integer or none.
			return dyn
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TIpon):
		switch key {
		case "addr":
			return []Value{core.NewCarrier(TString)}
		case "version":
			return []Value{core.NewCarrier(TInteger)}
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(THoston):
		switch key {
		case "host", "authority":
			return []Value{core.NewCarrier(TString)}
		case "port":
			return dyn // optional per instance — Integer or none
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TSemveron):
		switch key {
		case "major", "minor", "patch":
			return []Value{core.NewCarrier(TInteger)}
		case "release", "version":
			return []Value{core.NewCarrier(TString)}
		case "stable":
			return []Value{core.NewCarrier(core.TBoolean)}
		case "prereleaseParts", "buildParts":
			return []Value{core.NewCarrierTypedList(TString)}
		case "prerelease", "build":
			return dyn // optional per instance — String or none
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TCidron):
		switch key {
		case "cidr", "addr":
			return []Value{core.NewCarrier(TString)}
		case "prefix", "version", "hostbits":
			return []Value{core.NewCarrier(TInteger)}
		case "count":
			return dyn // Integer or BigInteger per instance
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TMacon):
		switch key {
		case "addr", "oui":
			return []Value{core.NewCarrier(TString)}
		case "bits":
			return []Value{core.NewCarrier(TInteger)}
		case "eui64", "multicast", "local", "broadcast":
			return []Value{core.NewCarrier(core.TBoolean)}
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TColoron):
		switch key {
		case "r", "g", "b", "a":
			return []Value{core.NewCarrier(TInteger)}
		case "hex", "css":
			return []Value{core.NewCarrier(TString)}
		case "opaque":
			return []Value{core.NewCarrier(core.TBoolean)}
		case "alpha":
			return []Value{core.NewCarrier(core.TFloat)}
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TMimon):
		switch key {
		case "type", "subtype", "essence", "mime":
			return []Value{core.NewCarrier(TString)}
		case "params", "suffix", "facet":
			return dyn // optional per instance — Map/String or none
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TQion):
		switch key {
		case "code", "display":
			return []Value{core.NewCarrier(TString)}
		case "amount":
			return []Value{core.NewCarrier(TBigDecimal)}
		case "minor":
			return []Value{core.NewCarrier(TInteger)}
		case "negative":
			return []Value{core.NewCarrier(core.TBoolean)}
		case "units":
			return dyn // Integer or none (overflow) per instance
		}
		return []Value{core.NewCarrier(core.TNone)}
	case t.ConformsTo(TPhonon):
		switch key {
		case "e164", "digits":
			return []Value{core.NewCarrier(TString)}
		case "length":
			return []Value{core.NewCarrier(TInteger)}
		}
		return []Value{core.NewCarrier(core.TNone)}
	}
	if schema, ok := MicronSchemaFor(t); ok {
		if fv, ok := schema.Get(key); ok {
			ft := core.ValueType(fv)
			if ft == nil || ft.ConformsTo(core.TFunction) {
				return dyn
			}
			return []Value{core.NewCarrier(ft)}
		}
		return []Value{core.NewCarrier(core.TNone)}
	}
	return dyn
}
