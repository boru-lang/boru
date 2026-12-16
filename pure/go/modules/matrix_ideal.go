package modules

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// This file makes Tensor, Matrix and Vector first-class type-kinds —
// Ideals (see core/go/ideal.go and design/IDEAL.10.md). Matrix
// and Vector refine Tensor: a Matrix is a rank-2 tensor, a Vector a
// rank-1 tensor. The kinds are registered when `boru:matrix-util` is
// imported, after which `type` constructs shaped tensor types and
// `make` instantiates them.

// TensorTypeInfo is a constructed (shaped) tensor type — the result of
// `type Matrix {rows:3 cols:3}`. Kind names the type-kind ("Tensor",
// "Matrix", "Vector"); Shape is the fixed shape every instance must
// match. It embeds core.HostTypeBody so the kernel's type machinery
// (IsTypeBody, TypeOf, InstallType) recognises a value carrying it,
// through ExtensionPayload, as a type rather than an instance.
type TensorTypeInfo struct {
	core.HostTypeBody
	Kind  string
	Shape []int
}

// tensorTypeInfo extracts a TensorTypeInfo from a constructed-type value.
func tensorTypeInfo(v core.Value) (TensorTypeInfo, bool) {
	if ep, ok := v.Data().(core.ExtensionPayload); ok {
		ti, ok := ep.Body.(TensorTypeInfo)
		return ti, ok
	}
	return TensorTypeInfo{}, false
}

// registerTensorIdeals installs the Tensor, Matrix and Vector
// type-kinds into r.Ideals. Matrix and Vector refine Tensor, so
// disabling the Tensor kind disables the whole family. Called from
// buildMatrix, so the kinds become available exactly when
// `boru:matrix-util` is imported — a host module dynamically extending the
// type system, the property the Ideal registry exists to provide.
func registerTensorIdeals(r *core.Registry, tt TensorModuleTypes) {
	if r == nil {
		return
	}
	tensor := &core.Ideal{
		Name:        "Tensor",
		Enabled:     true,
		Accepts:     tensorAccepts(tt.Tensor, "Tensor"),
		Construct:   tensorConstruct("Tensor", tt.Tensor),
		Instantiate: tensorInstantiate("Tensor", tt.Tensor),
	}
	matrix := &core.Ideal{
		Name:        "Matrix",
		Enabled:     true,
		Refines:     tensor,
		Accepts:     tensorAccepts(tt.Matrix, "Matrix"),
		Construct:   tensorConstruct("Matrix", tt.Matrix),
		Instantiate: tensorInstantiate("Matrix", tt.Matrix),
	}
	vector := &core.Ideal{
		Name:        "Vector",
		Enabled:     true,
		Refines:     tensor,
		Accepts:     tensorAccepts(tt.Vector, "Vector"),
		Construct:   tensorConstruct("Vector", tt.Vector),
		Instantiate: tensorInstantiate("Vector", tt.Vector),
	}
	r.Ideals.Register(tensor)
	r.Ideals.Register(matrix)
	r.Ideals.Register(vector)
}

// tensorAccepts builds the dispatch predicate for a tensor kind: it
// claims the bare kind literal and any constructed type of that kind.
// It deliberately does not claim instances — Accepts answers "is this
// a type of my kind", the question `type` and `make` ask of a target.
func tensorAccepts(vt *core.Type, kind string) func(core.Value) bool {
	return func(v core.Value) bool {
		if core.IsBareTypeNode(&v) {
			// A bare type literal IS its lattice node (by-value copy
			// post the type/value merge), so test the value's own
			// identity, not v.Parent (which is the supertype).
			return (&v).Equal(vt)
		}
		ti, ok := tensorTypeInfo(v)
		return ok && ti.Kind == kind
	}
}

// tensorConstruct is the Ideal.Construct body for a tensor kind — it
// builds a shaped type from `refine <kind> <shape-spec>`.
func tensorConstruct(kind string, vt *core.Type) func(base, arg core.Value, r *core.Registry) ([]core.Value, error) {
	return func(base, arg core.Value, r *core.Registry) ([]core.Value, error) {
		if base.Data() != nil {
			return nil, r.BoruError("type_error",
				fmt.Sprintf("refine %s: a shaped tensor type has no subtyping — construct from the bare %s literal", kind, kind),
				"refine")
		}
		shape, err := parseTensorShapeSpec(kind, arg)
		if err != nil {
			return nil, r.BoruError("type_error", err.Error(), "refine")
		}
		return []core.Value{core.NewExtension(vt, TensorTypeInfo{Kind: kind, Shape: shape})}, nil
	}
}

// tensorInstantiate is the Ideal.Instantiate body for a tensor kind —
// it builds a concrete tensor from `make <type> <data>`, validating
// the data shape against the type's fixed shape when the target is a
// constructed (shaped) type.
func tensorInstantiate(kind string, vt *core.Type) func(typ, data core.Value, r *core.Registry) ([]core.Value, error) {
	return func(typ, data core.Value, _ *core.Registry) ([]core.Value, error) {
		td, err := buildTensor(kind, data)
		if err != nil {
			return nil, err
		}
		if ti, ok := tensorTypeInfo(typ); ok && len(ti.Shape) > 0 {
			if !shapeEqual(ti.Shape, td.Shape) {
				return nil, fmt.Errorf("make %s: data shape %s does not match type shape %s",
					kind, shapeString(td.Shape), shapeString(ti.Shape))
			}
		}
		return []core.Value{tensorValue(vt, td)}, nil
	}
}

// --- shape-spec parsing (for `type`) ---

// parseTensorShapeSpec reads the shape map for `type <kind> <arg>`:
// Matrix {rows:R cols:C}, Vector {len:N}, Tensor {shape:[d0 d1 …]}.
func parseTensorShapeSpec(kind string, arg core.Value) ([]int, error) {
	m, err := core.AsMap(arg)
	if err != nil || m == nil {
		return nil, fmt.Errorf("type %s: expected a shape map %s", kind, shapeSpecHint(kind))
	}
	switch kind {
	case "Matrix":
		rows, err := shapeDim(m, "rows", kind)
		if err != nil {
			return nil, err
		}
		cols, err := shapeDim(m, "cols", kind)
		if err != nil {
			return nil, err
		}
		return shapeWithinCap(kind, []int64{rows, cols})
	case "Vector":
		n, err := shapeDim(m, "len", kind)
		if err != nil {
			return nil, err
		}
		return shapeWithinCap(kind, []int64{n})
	default: // Tensor
		dimsV, ok := m.Get("shape")
		if !ok {
			return nil, fmt.Errorf("type Tensor: expected a shape map %s", shapeSpecHint(kind))
		}
		return readDimList(dimsV)
	}
}

func shapeSpecHint(kind string) string {
	switch kind {
	case "Matrix":
		return "{rows:R cols:C}"
	case "Vector":
		return "{len:N}"
	default:
		return "{shape:[d0 d1 …]}"
	}
}

// shapeDim reads one positive-integer dimension from a shape map, as the
// Integer it is: shapeWithinCap tests the shape against the cap before its
// dimensions become ints.
func shapeDim(m core.ReadMap, key, kind string) (int64, error) {
	v, ok := m.Get(key)
	if !ok {
		return 0, fmt.Errorf("type %s: missing %q in the shape spec %s", kind, key, shapeSpecHint(kind))
	}
	n, err := core.AsInteger(v)
	if err != nil {
		return 0, fmt.Errorf("type %s: %q must be an integer", kind, key)
	}
	if n <= 0 {
		return 0, fmt.Errorf("type %s: %q must be a positive integer, got %d", kind, key, n)
	}
	return n, nil
}

// readDimList reads a list of positive integers as a tensor shape — a
// shaped type's, or the shape of `make`'s {shape data} map — and tests it
// against the cap as the Integers it holds (shapeWithinCap).
func readDimList(v core.Value) ([]int, error) {
	lst, _ := core.AsList(v)
	if lst.IsNil() {
		return nil, fmt.Errorf("type Tensor: shape must be a list of positive integers")
	}
	if lst.Len() == 0 {
		return nil, fmt.Errorf("type Tensor: shape must have at least one dimension")
	}
	dims := make([]int64, lst.Len())
	for i := 0; i < lst.Len(); i++ {
		n, err := core.AsInteger(lst.Get(i))
		if err != nil {
			return nil, fmt.Errorf("type Tensor: shape dimension %d must be an integer", i)
		}
		if n <= 0 {
			return nil, fmt.Errorf("type Tensor: shape dimension %d must be positive, got %d", i, n)
		}
		dims[i] = n
	}
	return shapeWithinCap("Tensor", dims)
}

// shapeWithinCap is a shape a program gave, as ints, or its refusal when
// the shape is past the element cap (capShape).
func shapeWithinCap(kind string, dims []int64) ([]int, error) {
	shape, ok := capShape(dims)
	if !ok {
		return nil, fmt.Errorf("type %s: shape %s exceeds the cap of %d elements", kind, shapeString(dims), maxMatrixElems)
	}
	return shape, nil
}

// --- tensor construction from data (for `make`) ---

// buildTensor builds a TensorData from the source data of `make`. Each
// kind reads its natural data form; Tensor additionally accepts the
// explicit {shape data} map.
func buildTensor(kind string, data core.Value) (TensorData, error) {
	switch kind {
	case "Vector":
		return vectorFromList(data)
	case "Matrix":
		return matrixFromRows(data)
	default: // Tensor
		return tensorFromData(data)
	}
}

// vectorFromList builds a rank-1 tensor from a flat list of numbers.
func vectorFromList(data core.Value) (TensorData, error) {
	nums, err := readFloatList(data, "make Vector")
	if err != nil {
		return TensorData{}, err
	}
	return TensorData{Shape: []int{len(nums)}, Data: nums}, nil
}

// tensorFromData builds a tensor of any rank — from an explicit
// {shape:[…] data:[…]} map, or by inferring the shape from nested
// lists.
func tensorFromData(data core.Value) (TensorData, error) {
	if m, err := core.AsMap(data); err == nil && m != nil {
		shapeV, hasShape := m.Get("shape")
		dataV, hasData := m.Get("data")
		if hasShape || hasData {
			if !hasShape || !hasData {
				return TensorData{}, fmt.Errorf("make Tensor: the map form needs both a shape and a data key")
			}
			shape, err := readDimList(shapeV)
			if err != nil {
				return TensorData{}, err
			}
			flat, err := readFloatList(dataV, "make Tensor")
			if err != nil {
				return TensorData{}, err
			}
			want := 1
			for _, d := range shape {
				want *= d
			}
			if want != len(flat) {
				return TensorData{}, fmt.Errorf("make Tensor: shape %s needs %d elements, data has %d",
					shapeString(shape), want, len(flat))
			}
			return TensorData{Shape: shape, Data: flat}, nil
		}
	}
	shape, flat, err := flattenNested(data)
	if err != nil {
		return TensorData{}, err
	}
	return TensorData{Shape: shape, Data: flat}, nil
}

// readFloatList reads a list of numbers as a []float64.
func readFloatList(v core.Value, ctx string) ([]float64, error) {
	lst, _ := core.AsList(v)
	if lst.IsNil() {
		return nil, fmt.Errorf("%s: expected a list of numbers", ctx)
	}
	nums := make([]float64, lst.Len())
	for i := 0; i < lst.Len(); i++ {
		n, err := core.AsNumber(lst.Get(i))
		if err != nil {
			return nil, fmt.Errorf("%s: element %d is not a number", ctx, i)
		}
		nums[i] = n
	}
	return nums, nil
}

// flattenNested infers a tensor shape from nested lists and flattens the
// data into row-major order. The shape is read down the first sub-tensor
// of each level and tested against the element cap before any number is
// read: lists that hold one sub-list many times over are cheap to build
// but flatten to the product of their lengths, and the cap holds them as
// it holds a shape a program gives as Integers. Every sub-tensor must then
// have the shape its level gives — ragged data is an error, met where a
// list's length differs, before what it holds is read. A sub-tensor is a
// level below its list, on the kernel's bound: data nested past
// core.MaxValueDepth, or a flex list that holds itself, is refused with
// `evaluation_limit` (NUR535).
func flattenNested(v core.Value) ([]int, []float64, error) {
	var w core.ValueWalk
	var dims []int64
	if err := nestedShapeOn(&w, v, &dims); err != nil {
		return nil, nil, err
	}
	shape, ok := capShape(dims)
	if !ok {
		return nil, nil, fmt.Errorf("make Tensor: shape %s exceeds the cap of %d elements",
			shapeString(dims), maxMatrixElems)
	}
	elems := 1
	for _, d := range shape {
		elems *= d
	}
	flat := make([]float64, 0, elems)
	if err := flattenShaped(v, shape, &flat); err != nil {
		return nil, nil, err
	}
	return shape, flat, nil
}

// nestedShapeOn appends to *dims the shape of the nested lists v, read
// down each level's first element on the walk w. A list whose first
// element is a number is a rank-1 leaf; a list's elements are a level
// below it.
func nestedShapeOn(w *core.ValueWalk, v core.Value, dims *[]int64) error {
	lst, _ := core.AsList(v)
	if lst.IsNil() {
		return fmt.Errorf("make Tensor: expected nested lists or a {shape data} map")
	}
	if lst.Len() == 0 {
		return fmt.Errorf("make Tensor: empty tensor")
	}
	*dims = append(*dims, int64(lst.Len()))
	if !w.Enter() {
		return core.ValueTooDeep("make Tensor")
	}
	defer w.Leave()
	if _, err := core.AsNumber(lst.Get(0)); err == nil {
		return nil
	}
	return nestedShapeOn(w, lst.Get(0), dims)
}

// flattenShaped appends the numbers of v to *flat in row-major order, where
// v must be a sub-tensor of the given shape: shape[0] numbers at rank 1,
// and otherwise shape[0] sub-tensors of shape shape[1:]. It goes no deeper
// than the shape, which nestedShapeOn read on the kernel's bound: a list
// that holds itself past its first element is read no deeper than the
// shape its first element gave.
func flattenShaped(v core.Value, shape []int, flat *[]float64) error {
	lst, _ := core.AsList(v)
	if lst.IsNil() {
		return fmt.Errorf("make Tensor: expected nested lists or a {shape data} map")
	}
	if len(shape) == 1 {
		nums, err := readFloatList(v, "make Tensor")
		if err != nil {
			return err
		}
		*flat = append(*flat, nums...)
		return nil
	}
	for i := 0; i < lst.Len(); i++ {
		sub := lst.Get(i)
		if s, _ := core.AsList(sub); !s.IsNil() && s.Len() != shape[1] {
			return fmt.Errorf("make Tensor: ragged data — sub-tensor %d has length %d, want %d",
				i, s.Len(), shape[1])
		}
		if err := flattenShaped(sub, shape[1:], flat); err != nil {
			return err
		}
	}
	return nil
}

// shapeEqual reports whether two shapes are element-wise equal.
func shapeEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
