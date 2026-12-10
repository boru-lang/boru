package core

import (
	"fmt"
	"strings"
)

// Instantiation of generic schemas (`of`, design/legacy/GENERICS.10.ignore; plan
// decisions D4/D5/D7/D8). The lang `of` word is a thin wrapper over
// InstantiateSchema; substitution recursion (nested `X of […]`,
// `Self of [T]`) re-enters here through GenInstRef resolution.

// PushGenBindings installs the placeholder type bindings for a spec's
// parameters (D1) so a downstream constructor body resolves them.
// Returns the names pushed, recorded on the spec for the consumer (or
// the orphan drain) to pop.
func PushGenBindings(r *Registry, spec *GenSpecInfo) {
	for i := range spec.Params {
		p := &spec.Params[i]
		if p.Node == nil {
			p.Node = MintTypeParam(r, *p)
		}
		r.Defs.PushType(p.Name, p.Node, NewTypeLiteral(p.Node))
		spec.Bound = append(spec.Bound, p.Name)
	}
}

// PopGenBindings removes exactly the placeholder bindings a spec
// pushed (D1 — the GenSpec-consuming constructor calls this after
// building its body; nested specs pop only their own names).
func PopGenBindings(r *Registry, spec *GenSpecInfo) {
	for i := len(spec.Bound) - 1; i >= 0; i-- {
		r.Defs.Pop(spec.Bound[i])
	}
	spec.Bound = nil
}

// ---- GenSpec consumption by the type constructors (D2, revised) ----
//
// The constructors call TakePendingGen at handler entry. When a spec
// is pending they build their body with the placeholders still bound
// (gen pushed them; record fields and fn params resolve type names at
// handler time), pop the bindings, and wrap the result as a
// TypeSchema for InstallType. The two helpers below moved here from the
// base language (basic/go), so that a constructor in a word library over
// the kernel alone (pure/go) consumes a spec as basic's fnsig does.

// GenWrapSchema finishes a generic constructor: pops the placeholder
// bindings and wraps the body as a TypeSchema of the given kind.
func GenWrapSchema(r *Registry, spec *GenSpecInfo, body Value, kind SchemaKind) ([]Value, error) {
	PopGenBindings(r, spec)
	info := &TypeSchemaInfo{Params: spec.Params, Body: body, Kind: kind}
	return []Value{NewTypeSchema(TType, info)}, nil
}

// GenUnsupported reports a constructor that cannot host a gen spec in
// v1, popping the bindings so nothing leaks.
func GenUnsupported(r *Registry, spec *GenSpecInfo, word string, got string) error {
	PopGenBindings(r, spec)
	return r.BoruErrorHint("gen_unsupported_constructor",
		fmt.Sprintf("gen: %s cannot build a generic schema from %s in v1", word, got), word,
		"hint: generic schemas are `gen [...] refine Record [...]`, `gen [...] class {...}`, or `gen [...] fnsig [...]`")
}

// genMemoKey builds the registry-local interning key for an
// instantiation (the const-interning pattern: a hidden Defs binding).
func genMemoKey(schemaID string, canon string) string {
	return genMemoPrefix + schemaID + ":" + canon
}

const genMemoPrefix = "__gen:"

// canonTypeArg renders one instantiation argument canonically for a
// message: canonTypeArgStrict, with the marker for an argument nested past
// MaxValueDepth.
func canonTypeArg(w *depthWalk, arg Value) string {
	s, err := canonTypeArgStrict(w, arg)
	if err != nil {
		return valueTooDeepText
	}
	return s
}

// canonTypeArgStrict renders one instantiation argument canonically for the
// memo key and the instantiation node's display name, on from the depth the
// walk w has reached (renderWithin): an instantiation reached from another's
// body renders its arguments a level below the reference to it. A named
// node renders by name; everything else by its canon — and an argument
// nested past MaxValueDepth has none: the marker every such value shares
// would make one instantiation of them all, so it is the `evaluation_limit`
// error.
func canonTypeArgStrict(w *depthWalk, arg Value) (string, error) {
	// A NAMED argument evaluates to its minted node (the Stage 2 flip);
	// canonicalise by its recorded declaration content so the named
	// refinement and its inline spelling instantiate identically —
	// `(H of [Pos]) teq (H of [(Integer gt 0)])` (edge-types-3). Class
	// and surface content re-reaches the node-name arm below through
	// its payload back-pointer, exactly as the body value always did.
	if IsBareTypeNode(&arg) {
		if body, ok := arg.TypeBody(); ok {
			arg = body
		}
	}
	if node := typeArgNode(arg); node != nil && node.Name() != "" {
		return node.Name(), nil
	}
	rw := renderWithin(w)
	return rw.endStrict(rw.canonBody(arg))
}

// typeArgNode returns the lattice node a type argument denotes, when
// it denotes one: a bare literal IS its node, an object/class type or
// surface carries its minted node in the payload.
func typeArgNode(arg Value) *Type {
	switch {
	case IsBareTypeNode(&arg):
		return &arg
	case IsClassType(&arg):
		oi, _ := AsClassType(arg)
		return oi.Type
	case IsSurfaceType(arg):
		si, _ := AsSurfaceType(arg)
		return si.Type
	}
	return nil
}

// containsTypeParam reports whether v (a type value) still references
// a placeholder — the F-bound / Self-recursion shape whose
// instantiation must be deferred (GenInstRef, D5). It walks v on w, a
// component a level down: past MaxValueDepth the answer is no and w is
// over, which the caller reads (instantiateSchema).
func containsTypeParam(w *depthWalk, v Value) bool {
	if IsBareTypeNode(&v) {
		return IsTypeParamNode(&v) || IDOf(&v) == IDOf(TSelf)
	}
	if IsGenInstRef(v) {
		ref, _ := AsGenInstRef(v)
		if w.containsTypeParamIn(ref.Head) {
			return true
		}
		for _, a := range ref.Args {
			if w.containsTypeParamIn(a) {
				return true
			}
		}
		return false
	}
	switch {
	case IsRecordType(v):
		ri, _ := AsRecordType(v)
		for _, k := range ri.Fields.Keys() {
			fv, _ := ri.Fields.Get(k)
			if w.containsTypeParamIn(fv) {
				return true
			}
		}
	case IsClassType(&v):
		oi, _ := AsClassType(v)
		for _, k := range oi.Fields.Keys() {
			fv, _ := oi.Fields.Get(k)
			if w.containsTypeParamIn(fv) {
				return true
			}
		}
	case IsTypedList(&v) || IsTypedMap(&v):
		ci, _ := AsChildType(v)
		// NOTE: a raw Word child (`[:T]` keeps T as a Word at schema
		// build time) cannot be classified without bindings; defer
		// detection stays literal-only and the word substitutes by
		// name at instantiation.
		return w.containsTypeParamIn(ci.Child)
	case IsDisjunct(&v):
		di, _ := AsDisjunct(v)
		for _, alt := range di.Alternatives {
			if w.containsTypeParamIn(alt) {
				return true
			}
		}
	case IsNegation(v):
		ni, _ := AsNegation(v)
		return w.containsTypeParamIn(ni.Inner)
	case v.Parent() != nil && v.Parent().Equal(TFnUndef):
		if fi, ok := v.Data().(FnUndefInfo); ok {
			for _, sig := range fi.Sigs {
				for _, p := range sig.Params {
					if p.Type != nil && (IsTypeParamNode(p.Type) || IDOf(p.Type) == IDOf(TSelf)) {
						return true
					}
					if p.Pattern != nil && w.containsTypeParamIn(*p.Pattern) {
						return true
					}
				}
				for _, rt := range sig.Returns {
					if rt != nil && (IsTypeParamNode(rt) || IDOf(rt) == IDOf(TSelf)) {
						return true
					}
				}
			}
		}
	}
	return false
}

// containsTypeParamIn tests a component of the type the walk is at, a
// level down.
func (w *depthWalk) containsTypeParamIn(v Value) bool {
	if !w.enter() {
		return false
	}
	defer w.leave()
	return containsTypeParam(w, v)
}

// SubstituteTypeParams rewrites v with every placeholder reference
// replaced per bindings (parameter name → concrete type argument).
// Generalises SubstituteSelf across the type-shape kinds a schema body
// can carry. selfNode, when non-nil, is the in-flight instantiation
// node `Self` references resolve to (D5 — the knot-tying for
// recursive schemas).
//
// It walks v, a component a level down, on a count (value_depth.go), and a
// reference to another instantiation instantiates it on the same count: a
// body nested past MaxValueDepth, or a recursion through instantiations
// that deep, is the evaluation_limit refusal (ValueTooDeep), unwrapped.
func SubstituteTypeParams(r *Registry, v Value, bindings map[string]Value, selfNode *Type) (Value, error) {
	var w depthWalk
	return substituteTypeParams(&w, r, v, bindings, selfNode)
}

// substituteIn substitutes in a component of the type the walk is at, a
// level down.
func (w *depthWalk) substituteIn(r *Registry, v Value, bindings map[string]Value, selfNode *Type) (Value, error) {
	if !w.enter() {
		return Value{}, ValueTooDeep("")
	}
	defer w.leave()
	return substituteTypeParams(w, r, v, bindings, selfNode)
}

// substituteTypeParams is SubstituteTypeParams on the walk w.
func substituteTypeParams(w *depthWalk, r *Registry, v Value, bindings map[string]Value, selfNode *Type) (Value, error) {
	// A RAW WORD naming a parameter: positions the field-type resolver
	// does not reach (a typed-list/map CHILD like `[:T]` stays a Word
	// at schema-build time) substitute by name here. Words naming
	// nothing in the bindings pass through (they resolve, or fail,
	// exactly as they would in a non-generic body).
	if IsWord(&v) {
		if w, err := AsWord(&v); err == nil {
			if b, ok := bindings[w.Name]; ok {
				return b, nil
			}
			if w.Name == "Self" && selfNode != nil {
				return NewTypeLiteral(selfNode), nil
			}
		}
		return v, nil
	}

	// Bare placeholder reference.
	if IsBareTypeNode(&v) {
		if name := TypeParamName(&v); name != "" {
			b, ok := bindings[name]
			if !ok {
				return Value{}, fmt.Errorf("unbound type parameter %q", name)
			}
			return b, nil
		}
		if IDOf(&v) == IDOf(TSelf) && selfNode != nil {
			return NewTypeLiteral(selfNode), nil
		}
		return v, nil
	}

	// Deferred instantiation (Self of [T], nested X of [T]).
	if IsGenInstRef(v) {
		ref, _ := AsGenInstRef(v)
		head, err := w.substituteIn(r, ref.Head, bindings, selfNode)
		if err != nil {
			return Value{}, err
		}
		args := make([]Value, len(ref.Args))
		for i, a := range ref.Args {
			sa, err := w.substituteIn(r, a, bindings, selfNode)
			if err != nil {
				return Value{}, err
			}
			args[i] = sa
		}
		// A Self head resolved to the in-flight node: the reference IS
		// the enclosing instantiation (same args by construction in the
		// direct-recursion case) — but with different args (e.g.
		// Self of [(Box of [T])]) it is a genuinely new instantiation
		// of the same schema.
		if IsBareTypeNode(&head) {
			hn := NodeOf(&head)
			if sinfo, ok := SchemaInfoOf(hn); ok {
				return instantiateSchema(w, r, sinfo, args)
			}
			if hn != nil && selfNode != nil && IDOf(hn) == IDOf(selfNode) {
				// Self resolved to the in-flight node and the schema
				// payload is reachable through its parent (the schema).
				if sinfo, ok := SchemaInfoOf(hn.Parent()); ok {
					return instantiateSchema(w, r, sinfo, args)
				}
				return NewTypeLiteral(selfNode), nil
			}
		}
		if sinfo, err := AsTypeSchema(head); err == nil {
			return instantiateSchema(w, r, sinfo, args)
		}
		return Value{}, fmt.Errorf("of: head does not resolve to a generic schema (got %s)", head.String())
	}

	switch {
	case IsRecordType(v):
		ri, _ := AsRecordType(v)
		fields := NewOrderedMap()
		for _, k := range ri.Fields.Keys() {
			fv, _ := ri.Fields.Get(k)
			sv, err := w.substituteIn(r, fv, bindings, selfNode)
			if err != nil {
				return Value{}, err
			}
			fields.Set(k, sv)
		}
		return NewRecordType(fields), nil

	case IsClassType(&v):
		oi, _ := AsClassType(v)
		fields := NewOrderedMap()
		for _, k := range oi.Fields.Keys() {
			fv, _ := oi.Fields.Get(k)
			sv, err := w.substituteIn(r, fv, bindings, selfNode)
			if err != nil {
				return Value{}, err
			}
			fields.Set(k, sv)
		}
		out := oi
		out.Fields = fields
		return NewValueRaw(v.Parent(), out), nil

	case IsTypedList(&v):
		ci, _ := AsChildType(v)
		child, err := w.substituteIn(r, ci.Child, bindings, selfNode)
		if err != nil {
			return Value{}, err
		}
		return NewTypedList(child), nil

	case IsTypedMap(&v):
		ci, _ := AsChildType(v)
		child, err := w.substituteIn(r, ci.Child, bindings, selfNode)
		if err != nil {
			return Value{}, err
		}
		return NewTypedMap(child), nil

	case IsDisjunct(&v):
		di, _ := AsDisjunct(v)
		alts := make([]Value, len(di.Alternatives))
		for i, alt := range di.Alternatives {
			sa, err := w.substituteIn(r, alt, bindings, selfNode)
			if err != nil {
				return Value{}, err
			}
			alts[i] = sa
		}
		return NewDisjunct(alts), nil

	case IsNegation(v):
		ni, _ := AsNegation(v)
		inner, err := w.substituteIn(r, ni.Inner, bindings, selfNode)
		if err != nil {
			return Value{}, err
		}
		return NewNegation(inner), nil

	case v.Parent() != nil && v.Parent().Equal(TFnUndef):
		fi, ok := v.Data().(FnUndefInfo)
		if !ok {
			return v, nil
		}
		out := FnUndefInfo{Sigs: make([]FnSigSpec, len(fi.Sigs))}
		for i, sig := range fi.Sigs {
			spec := FnSigSpec{
				Params:  make([]FnParam, len(sig.Params)),
				Returns: make([]*Type, len(sig.Returns)),
			}
			for j, p := range sig.Params {
				np := p
				if p.Type != nil {
					nt, err := substituteParamNode(r, p.Type, bindings, selfNode)
					if err != nil {
						return Value{}, err
					}
					np.Type = nt
				}
				if p.Pattern != nil {
					sp, err := w.substituteIn(r, *p.Pattern, bindings, selfNode)
					if err != nil {
						return Value{}, err
					}
					np.Pattern = &sp
				}
				spec.Params[j] = np
			}
			for j, rt := range sig.Returns {
				nt, err := substituteParamNode(r, rt, bindings, selfNode)
				if err != nil {
					return Value{}, err
				}
				spec.Returns[j] = nt
			}
			out.Sigs[i] = spec
		}
		return NewFnUndef(out), nil
	}

	// Concrete values (class field defaults like {count:0}) and every
	// other shape pass through untouched.
	return v, nil
}

// substituteParamNode swaps a *Type slot (an fn-shape param/return)
// when it is a placeholder or Self. The binding must denote a lattice
// node — fn-shape slots hold *Type, so a structural binding (a record
// literal) cannot occupy one (v1 pin; noted in GENERICS.10.md).
func substituteParamNode(r *Registry, t *Type, bindings map[string]Value, selfNode *Type) (*Type, error) {
	if t == nil {
		return nil, nil
	}
	if IDOf(t) == IDOf(TSelf) && selfNode != nil {
		return selfNode, nil
	}
	name := TypeParamName(t)
	if name == "" {
		return t, nil
	}
	b, ok := bindings[name]
	if !ok {
		return nil, fmt.Errorf("unbound type parameter %q", name)
	}
	if node := typeArgNode(b); node != nil {
		return NodeOf(node), nil
	}
	return nil, fmt.Errorf("type parameter %q: a generic fn-shape position needs a NAMED type argument, got %s", name, b.String())
}

// InstantiateSchema is the core of `of` (D4): validate arity and
// constraints, fill defaults (lazily substituted, D8), memoise per
// (schema, canonical args) via a hidden Defs binding, mint the
// instantiation node as a child of the schema node, and substitute the
// schema body. Returns the instantiated type VALUE (the body — what
// `make`, typed-def, and `is` consume); the minted node is its Parent.
//
// Args that still carry placeholders (inside another schema's body —
// F-bounds, Self recursion) defer: the result is a GenInstRef resolved
// at the enclosing instantiation.
//
// The args, their bounds and canons, and the body are walked on one count
// (value_depth.go), and an instantiation the body reaches runs on the same
// count, a level below the reference to it: args nested past MaxValueDepth,
// or a recursion through instantiations that deep, is the evaluation_limit
// refusal (ValueTooDeep), passed up as it is — said once, not once an
// instantiation — and each in-flight node is retired. Before the count, a
// schema whose body instantiated itself at a bigger argument (`Self of
// [[T]]`) recursed with no end (NUR474, NUR535).
func InstantiateSchema(r *Registry, info *TypeSchemaInfo, args []Value) (Value, error) {
	var w depthWalk
	return instantiateSchema(&w, r, info, args)
}

// instantiateSchema is InstantiateSchema on the walk w.
func instantiateSchema(w *depthWalk, r *Registry, info *TypeSchemaInfo, args []Value) (Value, error) {
	if info == nil || info.Type == nil {
		return Value{}, fmt.Errorf("of: schema has no minted node (declare it with def)")
	}

	// Deferred path: placeholders in the args.
	for _, a := range args {
		found := containsTypeParam(w, a)
		if err := w.refused(""); err != nil {
			return Value{}, err
		}
		if found {
			return NewGenInstRef(GenInstRef{Head: NewTypeLiteral(info.Type), Args: args}), nil
		}
	}

	// Arity: defaults fill missing trailing params (substituted
	// against the bindings collected so far — D8 lazy defaults).
	if len(args) > len(info.Params) {
		return Value{}, &BoruError{
			Code: "arity_mismatch",
			Detail: fmt.Sprintf("of: %s takes %d type parameter(s), got %d",
				schemaShortName(info), len(info.Params), len(args)),
		}
	}
	bindings := map[string]Value{}
	full := make([]Value, 0, len(info.Params))
	for i, p := range info.Params {
		var arg Value
		switch {
		case i < len(args):
			arg = args[i]
		case p.HasDefault:
			d, err := substituteTypeParams(w, r, p.Default, bindings, nil)
			if err != nil {
				if IsValueTooDeep(err) {
					return Value{}, err
				}
				return Value{}, fmt.Errorf("of: default for %s: %w", p.Name, err)
			}
			arg = d
		default:
			return Value{}, &BoruError{
				Code: "arity_mismatch",
				Detail: fmt.Sprintf("of: %s takes %d type parameter(s), got %d (no default for %s)",
					schemaShortName(info), len(info.Params), len(args), p.Name),
				Hint: "supply the missing type argument(s): " + schemaShortName(info) + " of [...]",
			}
		}
		// Constraint check (D7): Is-membership of the ARG TYPE in the
		// bound, via the registry-aware unifier so predicates,
		// disjuncts, negations, and surfaces all answer uniformly
		// (an abstract type arg checks containment — the surface and
		// lattice folds in unifyInner handle the literal-vs-literal
		// case).
		if p.HasBound {
			_, uerr := unifyContinuing(w, r, p.Bound, arg)
			if uerr.refused() {
				// The argument and the bound nest together past
				// MaxValueDepth: the bound is not decided (NUR535).
				return Value{}, ValueTooDeep("")
			}
			if uerr != nil {
				rw := renderWithin(w)
				return Value{}, &BoruError{
					Code: "constraint_violation",
					Detail: fmt.Sprintf("of: type argument %s for parameter %s does not satisfy its bound %s",
						canonTypeArg(w, arg), p.Name, rw.end(rw.canonBody(p.Bound))),
					Row: p.Pos.Row, Col: p.Pos.Col,
					Hint: "the bound was declared with `extends` at the schema's gen list",
				}
			}
		}
		bindings[p.Name] = arg
		full = append(full, arg)
	}

	// Memo lookup (const-interning pattern).
	canonArgs := make([]string, len(full))
	for i, a := range full {
		c, err := canonTypeArgStrict(w, a)
		if err != nil {
			return Value{}, err
		}
		canonArgs[i] = c
	}
	canon := strings.Join(canonArgs, " ")
	key := genMemoKey(IDOf(info.Type), canon)
	if body, ok := r.TopTypeBody(key); ok {
		return body, nil
	}

	// Mint the instantiation node as a child of the schema node, named
	// with the canonical instantiation string (D4; const-style
	// non-identifier names). Register the IN-FLIGHT node in the memo
	// BEFORE substituting the body so recursive references (Self of
	// [T]) tie the knot instead of looping.
	displayName := schemaShortName(info) + " of [" + canon + "]"
	node := r.Types.MintType(displayName, info.Type)
	r.Defs.PushType(key, node, NewTypeLiteral(node))

	body, err := substituteTypeParams(w, r, info.Body, bindings, node)
	if err != nil {
		r.Defs.Pop(key)
		r.Types.Retire(node)
		if IsValueTooDeep(err) {
			// As it is: a wrapper at each instantiation would carry its
			// name, which grows with the depth.
			return Value{}, err
		}
		return Value{}, fmt.Errorf("of: %s: %w", displayName, err)
	}

	// Shape the instantiated body per schema kind.
	switch info.Kind {
	case SchemaClass:
		oi, aerr := AsClassType(body)
		if aerr != nil {
			r.Defs.Pop(key)
			r.Types.Retire(node)
			return Value{}, fmt.Errorf("of: %s: class schema body is not an object type", displayName)
		}
		oi.Type = node
		oi.Name = displayName
		body = NewValueRaw(node, oi)
	default:
		// Records / fnsig shapes are STRUCTURAL kinds: the substituted
		// body keeps its structural identity (Parent=TMap / TFnUndef —
		// the record/fn-shape machinery keys on it). The minted node
		// serves the memo (one body Value per instantiation, so `teq`
		// sees identity) and naming; nominal instance identity is the
		// CLASS story (SchemaClass above).
	}

	// Replace the provisional memo body with the final one.
	r.Defs.Pop(key)
	r.Defs.PushType(key, node, body)
	return body, nil
}

// schemaShortName is the last path segment of the schema's installed
// name (Class/Box → Box); falls back to the node name pre-install.
func schemaShortName(info *TypeSchemaInfo) string {
	name := info.Name
	if name == "" && info.Type != nil {
		name = info.Type.Name()
	}
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		return "<schema>"
	}
	return name
}
