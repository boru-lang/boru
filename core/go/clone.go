package core

// Universal deep clone.
//
// CloneValue returns a deep, independent copy of any Value. The rule is
// payload-driven: every kernel payload variant (see payload.go) is
// classified as either MUTABLE — a container whose contents can change
// after construction, which must be duplicated so the clone and the
// original cannot alias — or IMMUTABLE — a scalar, time, type body,
// function, or engine marker that is safe to share because nothing can
// mutate it in place.
//
//   - Mutable, deep-copied: List, Map, FlexList, Store, Object
//     instance, Table, and an Error's raise-payload map. Pointer-backed
//     graphs (Store/FlexList/Object via their prototype or element
//     links) are cloned cycle-safely — a self-referential or shared node
//     is reproduced with the SAME sharing, never expanded infinitely.
//   - Immutable, shared: Integer/Float/Big*/String/Boolean/Atom/Pathon/
//     None, the Time family, every type body / descriptor, functions
//     (FnDef/FnUndef), and control markers. Sharing them is correct
//     because boru never mutates them in place.
//   - ExtensionPayload (host types): cloned via the optional DeepCloner
//     capability if the body implements it; otherwise shared.
//
// The clone preserves the original's Parent type, so a refine subtype, a
// typed list/map, or an object type survives the copy. Container clones
// receive a fresh ID (they are independent values), matching the kernel
// constructors. CloneValue never panics (ADR-005).
//
// The clone counts its depth (value_depth.go). A cycle through a pointer-
// backed node is cloned once, whatever its length; a value that nests past
// MaxValueDepth without one — a list a loop wrapped ten thousand times and
// more — has no copy the clone could finish, and is refused with the
// `evaluation_limit` error. Before the count it ended the host's process
// (NUR535). A store's prototype chain is a sequence of layers and not a
// nesting, and is copied by a loop (cloneStore).

// DeepCloner is the optional capability a host type stored in an
// ExtensionPayload implements to take part in deep cloning. DeepClone
// must return a fully independent copy of the body. Bodies that do not
// implement it are shared by the clone — safe for immutable host types,
// and the explicit, documented fallback for the kernel's opaque escape
// hatch.
type DeepCloner interface {
	DeepClone() any
}

// CloneValue returns a deep, independent copy of v. See the file comment
// for the per-payload contract. A value nested past MaxValueDepth is the
// `evaluation_limit` error (ValueTooDeep), and v comes back as it was.
func CloneValue(v Value) (Value, error) {
	c := cloner{seen: make(map[any]any)}
	out := c.clone(v)
	if err := c.refused(""); err != nil {
		return v, err
	}
	return out, nil
}

// IsMutablePayload reports whether data is a mutable container's payload —
// one the cloner duplicates rather than shares (see the file comment).
func IsMutablePayload(data Payload) bool {
	switch p := data.(type) {
	case ListPayload, MapPayload, *FlexListData, *WeakFlexMapData, *WeakFlexListData, *WeakFlexXmlData,
		*StoreInstanceInfo, ClassInstanceInfo, TableData, ErrorInfo:
		return true
	case ExtensionPayload:
		_, ok := p.Body.(DeepCloner)
		return ok
	}
	return false
}

// cloner carries the identity map that makes pointer-backed graphs
// clone cycle-safely: each original pointer payload maps to its single
// clone, so shared substructure stays shared and cycles terminate. It is a
// walk, too, and counts how deep in the value it is: a value inside the one
// being cloned is cloned a level down (cloneIn).
type cloner struct {
	seen map[any]any
	depthWalk
}

// cloneIn clones a value one level down. Past the limit it is v itself, and
// the walk is over: CloneValue drops what was built.
func (c *cloner) cloneIn(v Value) Value {
	if !c.enter() {
		return v
	}
	out := c.clone(v)
	c.leave()
	return out
}

// withPayload mints the clone of a mutable container: v's kind and facets
// around the new payload, under a fresh identity (MintLike) — the clone is
// a distinct value from the original.
func (c *cloner) withPayload(v Value, data Payload) Value {
	return MintLike(&v, data)
}

func (c *cloner) clone(v Value) Value {
	switch p := v.Data().(type) {
	case nil:
		// Type literal / bare lattice node — no payload to copy.
		return v

	case ListPayload:
		return c.withPayload(v, ListPayload{Elems: c.cloneSlice(p.Elems)})

	case MapPayload:
		return c.withPayload(v, MapPayload{M: c.cloneOrderedMap(p.M)})

	case *FlexListData:
		if cp, ok := c.seen[p]; ok {
			return c.withPayload(v, cp.(*FlexListData))
		}
		nd := &FlexListData{}
		c.seen[p] = nd
		nd.Elems = c.cloneSlice(p.Elems)
		return c.withPayload(v, nd)

	case *WeakFlexMapData:
		if cp, ok := c.seen[p]; ok {
			return c.withPayload(v, cp.(*WeakFlexMapData))
		}
		nd := CloneWeakFlexMapData(p, c.cloneIn)
		c.seen[p] = nd
		return c.withPayload(v, nd)

	case *WeakFlexListData:
		if cp, ok := c.seen[p]; ok {
			return c.withPayload(v, cp.(*WeakFlexListData))
		}
		nd := CloneWeakFlexListData(p, c.cloneIn)
		c.seen[p] = nd
		return c.withPayload(v, nd)

	case *WeakFlexXmlData:
		if cp, ok := c.seen[p]; ok {
			return c.withPayload(v, cp.(*WeakFlexXmlData))
		}
		nd := CloneWeakFlexXmlData(p, c.cloneIn, c.cloneOrderedMap)
		c.seen[p] = nd
		return c.withPayload(v, nd)

	case *StoreInstanceInfo:
		return c.withPayload(v, c.cloneStore(p))

	case ClassInstanceInfo:
		return c.withPayload(v, c.cloneObject(p))

	case TableData:
		nd := p                        // copy the value struct (Record/flags/name)
		nd.Rows = c.cloneSlice(p.Rows) // duplicate the row values
		return c.withPayload(v, nd)

	case ErrorInfo:
		nd := p // Message/Code are immutable strings
		if p.Data != nil {
			nd.Data = c.cloneOrderedMap(p.Data)
		}
		return c.withPayload(v, nd)

	case ExtensionPayload:
		if dc, ok := p.Body.(DeepCloner); ok {
			return c.withPayload(v, ExtensionPayload{Body: dc.DeepClone()})
		}
		// Opaque host body with no DeepCloner — share it (immutable by
		// contract, or the host opted out of deep cloning).
		return v

	default:
		// Immutable payload (scalars, time family, type bodies,
		// functions, markers) — sharing is correct; nothing mutates it.
		return v
	}
}

// cloneSlice deep-clones each element of a []Value into a fresh slice.
func (c *cloner) cloneSlice(src []Value) []Value {
	if src == nil {
		return nil
	}
	out := make([]Value, len(src))
	for i := range src {
		out[i] = c.cloneIn(src[i])
	}
	return out
}

// cloneOrderedMap deep-clones an *OrderedMap, preserving key order and
// cloning each value. Pointer identity is tracked so a map shared by two
// branches of the graph (or a cycle through a map) clones once.
func (c *cloner) cloneOrderedMap(m *OrderedMap) *OrderedMap {
	if m == nil {
		return nil
	}
	if cp, ok := c.seen[m]; ok {
		return cp.(*OrderedMap)
	}
	out := NewOrderedMap()
	out.Implicit = m.Implicit
	c.seen[m] = out
	for _, k := range m.Keys() {
		mv, _ := m.Get(k)
		out.Set(k, c.cloneIn(mv))
	}
	if m.Meta != nil {
		out.Meta = make(map[string]any, len(m.Meta))
		for k, mv := range m.Meta {
			out.Meta[k] = mv
		}
	}
	return out
}

// cloneStore deep-clones a *StoreInstanceInfo. The own Data layer is
// duplicated and its values cloned; the prototype chain is cloned too
// (cycle-guarded) so the copy inherits the same scope structure without
// aliasing it. The clone is detached — Parent/ParentKey reset — so it is
// a fresh root until re-inserted into a container, exactly like a store
// from `make Store`.
//
// The prototype chain is a sequence of layers, not a nesting: every write
// to a store adds one, so a loop makes it as long as the loop runs. It is
// cloned by a loop, each layer at the store's own depth, and no layer is a
// level of the count (a context written ten thousand times and more clones
// as one written once).
func (c *cloner) cloneStore(s *StoreInstanceInfo) *StoreInstanceInfo {
	if s == nil {
		return nil
	}
	if cp, ok := c.seen[s]; ok {
		return cp.(*StoreInstanceInfo)
	}
	head := c.cloneLayer(s)
	for out, p := head, s.Prototype; p != nil; p = p.Prototype {
		// A layer already cloned — one a layer above held in its Data —
		// came with the rest of the chain beneath it.
		if cp, ok := c.seen[p]; ok {
			out.Prototype = cp.(*StoreInstanceInfo)
			break
		}
		next := c.cloneLayer(p)
		out.Prototype = next
		out = next
	}
	return head
}

// cloneLayer clones one layer of a store, without its prototype: its own
// Data, each value a level down, and its tombstones.
func (c *cloner) cloneLayer(s *StoreInstanceInfo) *StoreInstanceInfo {
	out := &StoreInstanceInfo{TypeName: s.TypeName}
	c.seen[s] = out
	if s.Data != nil {
		out.Data = make(map[string]Value, len(s.Data))
		for k, mv := range s.Data {
			cv := c.cloneIn(mv)
			out.Data[k] = cv
			// Re-establish the COW back-link for nested stores so the
			// clone's own propagation stays internally consistent. A
			// refused walk hands a store back as it was, and the whole
			// clone is discarded: the original keeps its own link.
			if child, ok := cv.Data().(*StoreInstanceInfo); ok && !c.over {
				child.Parent = out
				child.ParentKey = k
			}
		}
	}
	// Tombstones travel with the layer: a clone that dropped them would
	// resurrect every deleted key through the cloned prototype chain.
	if s.Deleted != nil {
		out.Deleted = make(map[string]bool, len(s.Deleted))
		for k, d := range s.Deleted {
			out.Deleted[k] = d
		}
	}
	return out
}

// cloneObject deep-clones an ClassInstanceInfo: the field map is
// duplicated value-by-value. Instances are flat, so there is no
// prototype to clone. TypeRef is a shared type descriptor (immutable).
func (c *cloner) cloneObject(o ClassInstanceInfo) ClassInstanceInfo {
	out := ClassInstanceInfo{TypeRef: o.TypeRef}
	if o.Fields != nil {
		out.Fields = c.cloneOrderedMap(o.Fields)
	}
	return out
}
