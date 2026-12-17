package modules

import (
	"fmt"
	"math"

	"github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// TensorModuleTypes are the tensor types owned by boru:matrix-util,
// minted per import into the module's sub-registry by MintTensorTypes
// (the StreamKind / TemporalModuleTypes pattern — see
// design/OPEN-WORDS.0.md). Tensor values escape to the importer, so
// the mints draw IDs from the importing tree's counter —
// buildMatrix adopts the parent's sequence before minting. The
// former global registrations (FixedIDs 2000-2002) are retired; the
// types are reachable after import as MatrixUtil.Tensor /
// MatrixUtil.Matrix / MatrixUtil.Vector, and they are what anchors
// the module's add / sub / mul word extensions under the
// ownership-anchor rule (design/OPEN-WORDS.1.md R1: the module owns
// them). Matrix and Vector are lattice children of Tensor —
// a Matrix is a rank-2 tensor, a Vector a rank-1 tensor — so
// `is MatrixUtil.Tensor` holds for both.
type TensorModuleTypes struct {
	Tensor *core.Type
	Matrix *core.Type
	Vector *core.Type
}

// MintTensorTypes mints the tensor family into r's type table (r is
// boru:matrix-util's sub-registry) and returns the nodes. Tensor hangs
// under the global Ideal branch — the same lattice position the
// former global registrations occupied.
func MintTensorTypes(r *core.Registry) TensorModuleTypes {
	tensor := r.Types.MintTypeWithBehavior("Tensor", core.TIdeal, tensorFormatBehavior{})
	return TensorModuleTypes{
		Tensor: tensor,
		Matrix: r.Types.MintTypeWithBehavior("Matrix", tensor, tensorFormatBehavior{}),
		Vector: r.Types.MintTypeWithBehavior("Vector", tensor, tensorFormatBehavior{}),
	}
}

// TensorData is a concrete tensor value: a dense float64 array stored
// in row-major (C-contiguous) order with an explicit shape. The rank
// is len(Shape) — a Matrix is a rank-2 TensorData, a Vector rank-1.
// It replaces the former kernel MatrixData{Data,Rows,Cols} payload:
// the tensor types now carry their payload through ExtensionPayload,
// the host escape hatch, rather than a dedicated kernel variant.
type TensorData struct {
	Shape []int
	Data  []float64
}

// DeepClone satisfies core.DeepCloner so a deep copy of a value (`send`'s,
// at the process boundary) holds an independent tensor: the Shape and
// Data slices are copied rather than shared, so mutating the clone cannot
// touch the original.
func (t TensorData) DeepClone() any {
	shape := make([]int, len(t.Shape))
	copy(shape, t.Shape)
	data := make([]float64, len(t.Data))
	copy(data, t.Data)
	return TensorData{Shape: shape, Data: data}
}

// Rank reports the number of dimensions.
func (t TensorData) Rank() int { return len(t.Shape) }

// Rows reports the first dimension, or 0 for a rank-0 tensor.
func (t TensorData) Rows() int {
	if len(t.Shape) > 0 {
		return t.Shape[0]
	}
	return 0
}

// Cols reports the second dimension, or 0 for rank < 2.
func (t TensorData) Cols() int {
	if len(t.Shape) > 1 {
		return t.Shape[1]
	}
	return 0
}

// tensorFormatBehavior renders a tensor as "Kind(d0xd1x…)" —
// "Matrix(2x3)", "Vector(3)", "Tensor(2x3x4)". Shared by all three
// tensor types; Match and Equal defer to the kernel default. Replaces
// the former kernel-installed matrix Behavior.
type tensorFormatBehavior struct{}

func (tensorFormatBehavior) Match(v core.Value, t *core.Type) bool {
	if core.DefaultBehavior.Match(v, t) {
		return true
	}
	// Cross-import identity: every `import "boru:matrix-util"` mints its
	// own Tensor/Matrix/Vector nodes (per-import, like StreamKind), so a
	// tensor VALUE constructed by one import carries a Parent the
	// NOMINAL rule above cannot conform to another import's sig slots —
	// `MatrixUtil.cols mat` inside an imported library then finds no
	// signature for a caller-made Matrix, the wrapper parks as data, and
	// the library's whole matrix surface breaks. A tensor is a tensor:
	// match STRUCTURALLY by payload rank (only matrix-util code mints
	// TensorData, and this Match is only reachable through a
	// tensor-family node's Behavior). Matrix is a rank-2 tensor, Vector
	// rank-1, Tensor any rank — the same lattice meaning the minted
	// family declares.
	if td, ok := tensorPayload(v); ok {
		switch tensorKindName(t) {
		case "Matrix":
			return td.Rank() == 2
		case "Vector":
			return td.Rank() == 1
		default: // "Tensor"
			return true
		}
	}
	// A NON-concrete v (a check-mode carrier of another import's node —
	// the declared return of the caller's own `MatrixUtil.create`) has no
	// payload to rank; match by FAMILY KIND instead, gated on v's Parent
	// chain actually carrying this module's Behavior so an unrelated user
	// type that happens to be named "Matrix" cannot slip in.
	if v.Parent() != nil && isTensorFamilyNode(v.Parent()) {
		vk := tensorKindName(v.Parent())
		tk := tensorKindName(t)
		return tk == "Tensor" || vk == tk
	}
	return false
}

// isTensorFamilyNode reports whether t (or an ancestor) is a node minted
// by MintTensorTypes — identified by the module's own Behavior, the one
// marker every per-import mint shares and nothing else can forge.
func isTensorFamilyNode(t *core.Type) bool {
	for n := t; n != nil; n = n.Parent() {
		if _, ok := n.Behavior().(tensorFormatBehavior); ok {
			return true
		}
	}
	return false
}

func (tensorFormatBehavior) Equal(a, b core.Value) bool {
	return core.DefaultBehavior.Equal(a, b)
}

func (tensorFormatBehavior) Format(v core.Value) string {
	kind := tensorKindName(v.Parent())
	if td, ok := tensorPayload(v); ok {
		return kind + "(" + shapeString(td.Shape) + ")"
	}
	return kind
}

// Size of a tensor is its entry count — the number of scalars in the
// dense array, so a 3x3 Matrix sizes to 9 and a length-5 Vector to 5.
// This satisfies the kernel's core.Sizer capability, which SizeOf (the
// `size` word) consults.
func (tensorFormatBehavior) Size(v core.Value) int64 {
	return int64(len(AsTensor(v).Data))
}

// A Size that drifted from core.Sizer's signature would leave a tensor
// without a size; this makes it a build error.
var _ core.Sizer = tensorFormatBehavior{}

// tensorKindName names the tensor kind a type belongs to — by
// walking the parent chain for the kind names, so it needs no access
// to a particular import's mints (the format Behavior carries no
// state) and user refines (`def UMat refine (MatrixUtil.Matrix)`)
// report their kind through their ancestry.
func tensorKindName(vt *core.Type) string {
	for t := vt; t != nil; t = t.Parent() {
		switch t.Name() {
		case "Vector", "Matrix", "Tensor":
			return t.Name()
		}
	}
	return "Tensor"
}

// shapeString renders a shape as "d0xd1x…": a tensor's, or the Integers a
// program gave for one.
func shapeString[D int | int64](shape []D) string {
	if len(shape) == 0 {
		return "scalar"
	}
	out := ""
	for i, d := range shape {
		if i > 0 {
			out += "x"
		}
		out += fmt.Sprintf("%d", d)
	}
	return out
}

// tensorPayload extracts the TensorData payload from a tensor value.
func tensorPayload(v core.Value) (TensorData, bool) {
	if ep, ok := v.Data().(core.ExtensionPayload); ok {
		td, ok := ep.Body.(TensorData)
		return td, ok
	}
	return TensorData{}, false
}

// AsTensor extracts the TensorData payload from a tensor value,
// returning the zero TensorData when v carries no tensor payload.
func AsTensor(v core.Value) TensorData {
	td, _ := tensorPayload(v)
	return td
}

// matrixRowCore / matrixColCore / matrixAtCore / matrixScaleCore are the
// order-free cores behind the DUAL-signature accessors: each word carries
// its natural matrix-first forward sig AND the legacy data-last sig, and
// both handlers destructure into the same core (the matched sig disambiguates
// which slot holds what — Matrix and Integer/Number are disjoint). A core
// tests its index as the Integer it is, then makes it an int: made an int
// first, one past 2^31 would wrap where an int has 32 bits, and
// `MatrixUtil.row m 4294967296` would answer row 0.
func matrixRowCore(idx, mat core.Value) ([]core.Value, error) {
	r64, err := idx.AsConcreteInteger()
	if err != nil {
		return nil, err
	}
	m := AsTensor(mat)
	if r64 < 0 || r64 >= int64(m.Rows()) {
		return nil, fmt.Errorf("row: index %d out of bounds for %d rows", r64, m.Rows())
	}
	row := int(r64)
	elems := make([]core.Value, m.Cols())
	for j := 0; j < m.Cols(); j++ {
		elems[j] = core.NewFloat(m.Data[row*m.Cols()+j])
	}
	return []core.Value{core.NewList(elems)}, nil
}

func matrixColCore(idx, mat core.Value) ([]core.Value, error) {
	c64, err := idx.AsConcreteInteger()
	if err != nil {
		return nil, err
	}
	m := AsTensor(mat)
	if c64 < 0 || c64 >= int64(m.Cols()) {
		return nil, fmt.Errorf("col: index %d out of bounds for %d cols", c64, m.Cols())
	}
	col := int(c64)
	elems := make([]core.Value, m.Rows())
	for i := 0; i < m.Rows(); i++ {
		elems[i] = core.NewFloat(m.Data[i*m.Cols()+col])
	}
	return []core.Value{core.NewList(elems)}, nil
}

func matrixAtCore(rowV, colV, mat core.Value) ([]core.Value, error) {
	r64, err := rowV.AsConcreteInteger()
	if err != nil {
		return nil, err
	}
	c64, err := colV.AsConcreteInteger()
	if err != nil {
		return nil, err
	}
	m := AsTensor(mat)
	if r64 < 0 || r64 >= int64(m.Rows()) || c64 < 0 || c64 >= int64(m.Cols()) {
		return nil, fmt.Errorf("at: index (%d,%d) out of bounds for %dx%d matrix", r64, c64, m.Rows(), m.Cols())
	}
	row, col := int(r64), int(c64)
	return []core.Value{core.NewFloat(m.Data[row*m.Cols()+col])}, nil
}

func (tt TensorModuleTypes) matrixScaleCore(factor, mat core.Value) ([]core.Value, error) {
	s, err := core.AsNumber(factor)
	if err != nil {
		return nil, err
	}
	m := AsTensor(mat)
	data := make([]float64, len(m.Data))
	for i := range data {
		data[i] = m.Data[i] * s
	}
	return []core.Value{tt.newMatrix(m.Rows(), m.Cols(), data)}, nil
}

// tensorValue wraps a TensorData as a value of the given tensor type.
func tensorValue(vt *core.Type, td TensorData) core.Value {
	return core.NewExtension(vt, td)
}

// newMatrix builds a rank-2 tensor — a Matrix value of this import's mint.
func (tt TensorModuleTypes) newMatrix(rows, cols int, data []float64) core.Value {
	return tensorValue(tt.Matrix, TensorData{Shape: []int{rows, cols}, Data: data})
}

// maxMatrixElems caps the number of entries in a tensor whose shape a
// program gives (~134M float64 ≈ 1 GiB): the sizes `zeros`, `ones`,
// `fill` and `eye` take, a shaped type's dimensions and the shape of
// `make`'s {shape data} map — and the shapes the module works out from
// two others, `mat-mul`'s product and `create`'s rows by columns. It
// bounds the memory a single call can demand, and it fits an int on every
// platform.
const maxMatrixElems = 1 << 27

// capShape tests a shape as the Integers it holds against the element cap
// — each dimension, and their product — and answers it as ints. Made ints
// first, a dimension past 2^31 would wrap where an int has 32 bits (2^32
// to 0), and a product past 2^63 wraps everywhere: `make MatrixUtil.Tensor
// {shape: [4294967296 4294967296] data: []}` counted no elements, made a
// tensor with none, and `convert List` then sized its lists from that
// shape, asking for more memory than the machine had. Within the cap
// every dimension is the program's number on every platform. No dimension
// is negative: the callers refuse one first.
func capShape(dims []int64) ([]int, bool) {
	out := make([]int, len(dims))
	elems := int64(1)
	for i, d := range dims {
		if d > maxMatrixElems || (d > 0 && elems > maxMatrixElems/d) {
			return nil, false
		}
		elems *= d
		out[i] = int(d)
	}
	return out, true
}

// validDims tests the sizes a constructor is given, as the Integers they
// are, before they become ints: a negative size (make([]float64, neg)
// panics), or a matrix past the element cap (OOM), is refused — each size
// as well as their product, so a matrix with no columns cannot have 2^32
// rows. Returning an error here keeps these user-reachable conditions out
// of the panicking allocation path — see ADR-005.
func validDims(rows, cols int64) (int, int, error) {
	if rows < 0 || cols < 0 {
		return 0, 0, fmt.Errorf("matrix: dimensions must be non-negative, got %dx%d", rows, cols)
	}
	dims, ok := capShape([]int64{rows, cols})
	if !ok {
		return 0, 0, fmt.Errorf("matrix: %dx%d exceeds the cap of %d elements", rows, cols, maxMatrixElems)
	}
	return dims[0], dims[1], nil
}

// buildMatrix builds the "boru:matrix-util" native module. It registers
// Go-implemented matrix words into an isolated sub-registry and returns a
// ModuleDesc with a "matrix" export containing FnDef wrappers for each word.
func buildMatrix(parent *core.Registry) (core.ModuleDesc, error) {
	subReg, err := pure.ModuleHome("boru:matrix-util")
	if err != nil { //covergate:allow ModuleHome given no natives fails only where core.NewRegistry does, which ModuleHome's own guard proves unreachable
		return core.ModuleDesc{}, err
	}
	// The tensor types escape to the importer (exported type literals,
	// the Parent tag on every tensor value, and the add/sub/mul word-
	// extension signatures), so they draw IDs from the importing tree's
	// counter — see core TypeTable.mintID and the boru:io StreamKind
	// precedent.
	subReg.Types.AdoptSeqFrom(parent.Types)
	tt := MintTensorTypes(subReg)

	if err := pure.RegisterNatives(subReg, matrixNatives(tt)...); err != nil { //covergate:allow matrixNatives' names are fixed literals that core.ValidateWordName accepts, the only refusal RegisterNativeFunc records
		return core.ModuleDesc{}, err
	}

	// Install the Tensor/Matrix/Vector type-kinds into the importing
	// registry so `refine` constructs shaped types and `make`
	// instantiates them (via the exported literals — e.g.
	// `make MatrixUtil.Matrix [[1 2][3 4]]`).
	registerTensorIdeals(parent, tt)

	exports := core.NewOrderedMap()

	// Construction
	exports.Set("create", pure.WrapTyped("matrix-make", subReg, tt.Matrix, core.TList))
	exports.Set("zeros", pure.WrapTyped("matrix-zeros", subReg, tt.Matrix, core.TInteger, core.TInteger))
	exports.Set("ones", pure.WrapTyped("matrix-ones", subReg, tt.Matrix, core.TInteger, core.TInteger))
	exports.Set("eye", pure.WrapTyped("matrix-eye", subReg, tt.Matrix, core.TInteger))
	exports.Set("fill", pure.WrapTyped("matrix-fill", subReg, tt.Matrix, core.TInteger, core.TInteger, core.TNumber))

	// Shape. No `size` export: the core `size` word already reports a
	// tensor's entry count via the Sizer behavior (TensorData), so a
	// MatrixUtil.size would only shadow it — see ADR-001.
	exports.Set("rows", pure.WrapTyped("matrix-rows", subReg, core.TInteger, tt.Matrix))
	exports.Set("cols", pure.WrapTyped("matrix-cols", subReg, core.TInteger, tt.Matrix))

	// Access. elem's wrapper Params keep the user-facing positional
	// order `mat row col` (deepest→top) so the wrapper resolves as
	// before; the underlying NativeFunc sig is the reverse (top-down)
	// and is "data-last" by virtue of mat being deepest.
	exports.Set("elem", pure.Wrap("matrix-at", subReg,
		pure.TypeSig([]*core.Type{tt.Matrix, core.TInteger, core.TInteger}, core.TFloat),
		pure.TypeSig([]*core.Type{core.TInteger, core.TInteger, tt.Matrix}, core.TFloat)))
	exports.Set("row", pure.Wrap("matrix-row", subReg,
		pure.TypeSig([]*core.Type{tt.Matrix, core.TInteger}, core.TList),
		pure.TypeSig([]*core.Type{core.TInteger, tt.Matrix}, core.TList)))
	exports.Set("col", pure.Wrap("matrix-col", subReg,
		pure.TypeSig([]*core.Type{tt.Matrix, core.TInteger}, core.TList),
		pure.TypeSig([]*core.Type{core.TInteger, tt.Matrix}, core.TList)))

	// Arithmetic
	exports.Set("mat-add", pure.WrapTyped("matrix-mat-add", subReg, tt.Matrix, tt.Matrix, tt.Matrix))
	exports.Set("mat-sub", pure.WrapTyped("matrix-mat-sub", subReg, tt.Matrix, tt.Matrix, tt.Matrix))
	exports.Set("mat-mul", pure.WrapTyped("matrix-mat-mul", subReg, tt.Matrix, tt.Matrix, tt.Matrix))
	exports.Set("scale", pure.Wrap("matrix-scale", subReg,
		pure.TypeSig([]*core.Type{tt.Matrix, core.TNumber}, tt.Matrix),
		pure.TypeSig([]*core.Type{core.TNumber, tt.Matrix}, tt.Matrix)))
	exports.Set("mat-emul", pure.WrapTyped("matrix-mat-emul", subReg, tt.Matrix, tt.Matrix, tt.Matrix))

	// Transform. The flat row-major list of entries is exported as
	// `values`, not `flatten`, so it does not shadow the core `flatten`
	// word (ADR-001). `transpose` is a boru:array-util module word, not a
	// core word, so MatrixUtil.transpose is fine.
	exports.Set("transpose", pure.WrapTyped("matrix-transpose", subReg, tt.Matrix, tt.Matrix))
	exports.Set("values", pure.WrapTyped("matrix-flatten", subReg, core.TList, tt.Matrix))

	// Aggregation
	exports.Set("sum", pure.WrapTyped("matrix-sum", subReg, core.TFloat, tt.Matrix))
	exports.Set("tr", pure.WrapTyped("matrix-trace", subReg, core.TFloat, tt.Matrix))
	exports.Set("det", pure.WrapTyped("matrix-det", subReg, core.TFloat, tt.Matrix))

	// Vector
	exports.Set("dot", pure.WrapTyped("matrix-dot", subReg, core.TFloat, core.TList, core.TList))

	// The module-owned tensor types, exported as type literals so the
	// importer can reference them — `make MatrixUtil.Matrix [[1 2][3 4]]`,
	// `x is MatrixUtil.Tensor` — mirroring IO.StreamKind.
	exports.Set("Tensor", core.NewTypeLiteral(tt.Tensor))
	exports.Set("Matrix", core.NewTypeLiteral(tt.Matrix))
	exports.Set("Vector", core.NewTypeLiteral(tt.Vector))

	// The matrix arithmetic, exported as WORD EXTENSIONS: import
	// transplants [Matrix Matrix] overloads onto the importer's bare
	// add / sub / mul (and MatrixUtil.add etc. work namespaced). The
	// minted Matrix type is what satisfies the module-scope user-type
	// rule; mat-add / mat-sub / mat-mul stay as aliases.
	for _, ext := range TensorArithmeticExtensions(tt) {
		exports.Set(ext.Extends, core.NewFunction(ext))
	}

	return pure.NativeDesc(parent, "MatrixUtil", subReg, exports), nil
}

// --- Word definitions ---

// MatrixNatives is the consolidated NativeFunc slice for the matrix
// module's Go-implemented words. Replaces the per-word
// registerMatrix* functions and the master registerAllMatrixWords
// aggregator.
// matrixMakeHandler builds the pure `matrix-make` construction handler —
// NAMED so the sig wires the same function as both the runtime Impl and
// the check-mode DryPassReturns mirror.
func matrixMakeHandler(tt TensorModuleTypes) func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		td, err := matrixFromRows(args[0])
		if err != nil {
			return nil, err
		}
		return []core.Value{tensorValue(tt.Matrix, td)}, nil
	}
}

// matrixNatives builds the module's Go-implemented words,
// parameterised by the per-import tensor mints.
func matrixNatives(tt TensorModuleTypes) []core.NativeFunc {
	return []core.NativeFunc{
		// Construction.
		{
			Name: "matrix-make",

			// Pure construction: the DryPassReturns mirror flags a
			// top-level create over a concrete ragged/malformed row list
			// with the runtime's own error.
			Signatures: []core.Signature{{
				Args:      []*core.Type{core.TList},
				Impl:      core.Go(matrixMakeHandler(tt)),
				ReturnsFn: check.DryPassReturns(matrixMakeHandler(tt), tt.Matrix),
				Returns:   []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		{
			// rows cols zeros → args[0]=cols (top), args[1]=rows (deeper)
			Name: "matrix-zeros",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					r64, err := args[1].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					c64, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					rows, cols, err := validDims(r64, c64)
					if err != nil {
						return nil, err
					}
					data := make([]float64, rows*cols)
					return []core.Value{tt.newMatrix(rows, cols, data)}, nil
				}),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		{
			// rows cols ones → args[0]=cols (top), args[1]=rows (deeper)
			Name: "matrix-ones",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					r64, err := args[1].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					c64, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					rows, cols, err := validDims(r64, c64)
					if err != nil {
						return nil, err
					}
					data := make([]float64, rows*cols)
					for i := range data {
						data[i] = 1.0
					}
					return []core.Value{tt.newMatrix(rows, cols, data)}, nil
				}),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-eye",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					n64, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					n, _, err := validDims(n64, n64)
					if err != nil {
						return nil, err
					}
					data := make([]float64, n*n)
					for i := 0; i < n; i++ {
						data[i*n+i] = 1.0
					}
					return []core.Value{tt.newMatrix(n, n, data)}, nil
				}),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-fill",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger, core.TNumber},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					r64, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					c64, err := args[1].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					val, err := core.AsNumber(args[2])
					if err != nil {
						return nil, err
					}
					rows, cols, err := validDims(r64, c64)
					if err != nil {
						return nil, err
					}
					data := make([]float64, rows*cols)
					for i := range data {
						data[i] = val
					}
					return []core.Value{tt.newMatrix(rows, cols, data)}, nil
				}),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		// Shape.
		{
			Name: "matrix-rows",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					m := AsTensor(args[0])
					return []core.Value{core.NewInteger(int64(m.Rows()))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-cols",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					m := AsTensor(args[0])
					return []core.Value{core.NewInteger(int64(m.Cols()))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-size",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					m := AsTensor(args[0])
					return []core.Value{core.NewInteger(int64(m.Rows() * m.Cols()))}, nil
				}),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}},
		},
		// Access.
		{
			Name: "matrix-at",

			// DUAL sig orders (see matrix-row): matrix-first is the natural
			// forward form (`MatrixUtil.elem mat row col`); data-last
			// [col, row, mat] keeps the legacy stack form (`mat row col
			// matrix-at` binds sig[0]=col (top), sig[1]=row, sig[2]=mat).
			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix, core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return matrixAtCore(args[1], args[2], args[0])
				}),
				Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
			}, {
				Args: []*core.Type{core.TInteger, core.TInteger, tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return matrixAtCore(args[1], args[0], args[2])
				}),
				Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-row",

			// DUAL sig orders: matrix-first is the natural forward form
			// (`MatrixUtil.row mat 1` — the order the wrapper advertises);
			// index-first keeps the legacy stack form (`(mat) MatrixUtil.row 1`)
			// dispatching. Matrix and Integer are disjoint, so the matched
			// sig tells the shared core which slot holds what.
			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return matrixRowCore(args[1], args[0])
				}),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}, {
				Args: []*core.Type{core.TInteger, tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return matrixRowCore(args[0], args[1])
				}),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-col",

			// DUAL sig orders — see matrix-row.
			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return matrixColCore(args[1], args[0])
				}),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}, {
				Args: []*core.Type{core.TInteger, tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return matrixColCore(args[0], args[1])
				}),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}},
		},
		// Arithmetic.
		{
			Name: "matrix-mat-add",

			Signatures: []core.Signature{{
				Args:    []*core.Type{tt.Matrix, tt.Matrix},
				Impl:    core.Go(tt.matAddHandler),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		{
			// a b mat-sub → args[0]=b (top), args[1]=a
			Name: "matrix-mat-sub",

			Signatures: []core.Signature{{
				Args:    []*core.Type{tt.Matrix, tt.Matrix},
				Impl:    core.Go(tt.matSubHandler),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		{
			// a b mat-mul → args[0]=b (top), args[1]=a
			Name: "matrix-mat-mul",

			Signatures: []core.Signature{{
				Args:    []*core.Type{tt.Matrix, tt.Matrix},
				Impl:    core.Go(tt.matMulHandler),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-scale",

			// DUAL sig orders — see matrix-row.
			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix, core.TNumber},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return tt.matrixScaleCore(args[1], args[0])
				}),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}, {
				Args: []*core.Type{core.TNumber, tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return tt.matrixScaleCore(args[0], args[1])
				}),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-mat-emul",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix, tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					a := AsTensor(args[0])
					b := AsTensor(args[1])
					if a.Rows() != b.Rows() || a.Cols() != b.Cols() {
						return nil, fmt.Errorf("mat-emul: dimension mismatch %dx%d vs %dx%d", a.Rows(), a.Cols(), b.Rows(), b.Cols())
					}
					data := make([]float64, len(a.Data))
					for i := range data {
						data[i] = a.Data[i] * b.Data[i]
					}
					return []core.Value{tt.newMatrix(a.Rows(), a.Cols(), data)}, nil
				}),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		// Transform.
		{
			Name: "matrix-transpose",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					m := AsTensor(args[0])
					data := make([]float64, len(m.Data))
					for i := 0; i < m.Rows(); i++ {
						for j := 0; j < m.Cols(); j++ {
							data[j*m.Rows()+i] = m.Data[i*m.Cols()+j]
						}
					}
					return []core.Value{tt.newMatrix(m.Cols(), m.Rows(), data)}, nil
				}),
				Returns: []*core.Type{tt.Matrix}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-flatten",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					m := AsTensor(args[0])
					elems := make([]core.Value, len(m.Data))
					for i, v := range m.Data {
						elems[i] = core.NewFloat(v)
					}
					return []core.Value{core.NewList(elems)}, nil
				}),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}},
		},
		// Aggregation.
		{
			Name: "matrix-sum",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					m := AsTensor(args[0])
					s := 0.0
					for _, v := range m.Data {
						s += v
					}
					return []core.Value{core.NewFloat(s)}, nil
				}),
				Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-trace",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					m := AsTensor(args[0])
					if m.Rows() != m.Cols() {
						return nil, fmt.Errorf("trace: not square (%dx%d)", m.Rows(), m.Cols())
					}
					s := 0.0
					for i := 0; i < m.Rows(); i++ {
						s += m.Data[i*m.Cols()+i]
					}
					return []core.Value{core.NewFloat(s)}, nil
				}),
				Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
			}},
		},
		{
			Name: "matrix-det",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Matrix},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					m := AsTensor(args[0])
					d, err := matDet(m)
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewFloat(d)}, nil
				}),
				Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
			}},
		},
		// Vector.
		{
			Name: "matrix-dot",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TList, core.TList},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					a, _ := core.AsList(args[0])
					b, _ := core.AsList(args[1])
					if a.IsNil() || b.IsNil() {
						return nil, fmt.Errorf("dot: expected two lists")
					}
					if a.Len() != b.Len() {
						return nil, fmt.Errorf("dot: length mismatch %d vs %d", a.Len(), b.Len())
					}
					s := 0.0
					for i := 0; i < a.Len(); i++ {
						av, err := core.AsNumber(a.Get(i))
						if err != nil {
							return nil, err
						}
						bv, err := core.AsNumber(b.Get(i))
						if err != nil {
							return nil, err
						}
						s += av * bv
					}
					return []core.Value{core.NewFloat(s)}, nil
				}),
				Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
			}},
		},
	}
}

// matAddHandler / matSubHandler / matMulHandler are the shared
// matrix-arithmetic handlers: each backs BOTH the namespaced mat-*
// word and the module's add / sub / mul word extension, so the two
// surfaces cannot drift. Arg order follows the kernel convention —
// args[1] op args[0] for the non-commutative ops, matching mat-sub /
// mat-mul's historical stack reading (`a b mat-sub` → a-b).
func (tt TensorModuleTypes) matAddHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	a := AsTensor(args[0])
	b := AsTensor(args[1])
	if a.Rows() != b.Rows() || a.Cols() != b.Cols() {
		return nil, fmt.Errorf("mat-add: dimension mismatch %dx%d vs %dx%d", a.Rows(), a.Cols(), b.Rows(), b.Cols())
	}
	data := make([]float64, len(a.Data))
	for i := range data {
		data[i] = a.Data[i] + b.Data[i]
	}
	return []core.Value{tt.newMatrix(a.Rows(), a.Cols(), data)}, nil
}

func (tt TensorModuleTypes) matSubHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	a := AsTensor(args[1])
	b := AsTensor(args[0])
	if a.Rows() != b.Rows() || a.Cols() != b.Cols() {
		return nil, fmt.Errorf("mat-sub: dimension mismatch %dx%d vs %dx%d", a.Rows(), a.Cols(), b.Rows(), b.Cols())
	}
	data := make([]float64, len(a.Data))
	for i := range data {
		data[i] = a.Data[i] - b.Data[i]
	}
	return []core.Value{tt.newMatrix(a.Rows(), a.Cols(), data)}, nil
}

func (tt TensorModuleTypes) matMulHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	a := AsTensor(args[1])
	b := AsTensor(args[0])
	result, err := matMul(a, b)
	if err != nil {
		return nil, err
	}
	return []core.Value{tensorValue(tt.Matrix, result)}, nil
}

// TensorArithmeticExtensions builds the add / sub / mul WORD-EXTENSION
// clones the module exports (design/OPEN-WORDS.0.md §6 migration 2):
// import transplants [Matrix Matrix] overloads onto the importer's
// bare add / sub / mul, anchored by the module's minted Matrix type.
// The mat-* words remain as aliases backed by the same handlers.
func TensorArithmeticExtensions(tt TensorModuleTypes) []core.FnDefInfo {
	return []core.FnDefInfo{
		core.NewWordExtension("boru:matrix-util", "add", []core.Signature{
			{Args: []*core.Type{tt.Matrix, tt.Matrix}, Impl: core.Go(tt.matAddHandler), Returns: []*core.Type{tt.Matrix}, BarrierPos: -1},
		}),
		core.NewWordExtension("boru:matrix-util", "sub", []core.Signature{
			{Args: []*core.Type{tt.Matrix, tt.Matrix}, Impl: core.Go(tt.matSubHandler), Returns: []*core.Type{tt.Matrix}, BarrierPos: -1},
		}),
		core.NewWordExtension("boru:matrix-util", "mul", []core.Signature{
			{Args: []*core.Type{tt.Matrix, tt.Matrix}, Impl: core.Go(tt.matMulHandler), Returns: []*core.Type{tt.Matrix}, BarrierPos: -1},
		}),
	}
}

// --- Internal helpers ---

// matrixFromRows builds a rank-2 TensorData from a list of equal-length
// row lists. Shared by the `matrix-make` word and the Matrix Ideal's
// Instantiate (see matrix_ideal.go) so `MatrixUtil.create` and
// `make Matrix …` agree.
func matrixFromRows(v core.Value) (TensorData, error) {
	rl, _ := core.AsList(v)
	if rl.IsNil() {
		return TensorData{}, fmt.Errorf("make: expected list of row lists")
	}
	rows := rl.Len()
	if rows == 0 {
		return TensorData{}, fmt.Errorf("make: empty list")
	}
	firstRow, _ := core.AsList(rl.Get(0))
	if firstRow.IsNil() {
		return TensorData{}, fmt.Errorf("make: first element is not a list")
	}
	cols := firstRow.Len()
	if cols == 0 {
		return TensorData{}, fmt.Errorf("make: first row is empty")
	}
	// The rows can be one list many times over, so rows by columns is
	// tested against the cap, as Integers, before the data is allocated:
	// as an int of 32 bits the product could wrap.
	if _, ok := capShape([]int64{int64(rows), int64(cols)}); !ok {
		return TensorData{}, fmt.Errorf("make: %dx%d exceeds the cap of %d elements", rows, cols, maxMatrixElems)
	}
	data := make([]float64, 0, rows*cols)
	for i := 0; i < rows; i++ {
		row, _ := core.AsList(rl.Get(i))
		if row.IsNil() {
			return TensorData{}, fmt.Errorf("make: row %d is not a list", i)
		}
		if row.Len() != cols {
			return TensorData{}, fmt.Errorf("make: row %d has %d elements, expected %d", i, row.Len(), cols)
		}
		for j := 0; j < cols; j++ {
			n, err := core.AsNumber(row.Get(j))
			if err != nil {
				return TensorData{}, err
			}
			data = append(data, n)
		}
	}
	return TensorData{Shape: []int{rows, cols}, Data: data}, nil
}

func matMul(a, b TensorData) (TensorData, error) {
	if a.Cols() != b.Rows() {
		return TensorData{}, fmt.Errorf("mat-mul: dimension mismatch %dx%d * %dx%d", a.Rows(), a.Cols(), b.Rows(), b.Cols())
	}
	rows, cols, inner := a.Rows(), b.Cols(), a.Cols()
	// Two matrices within the cap can make a product past it — 16384 rows
	// by none, times none by 16384 columns, is 2^28 elements — and as an
	// int of 32 bits rows*cols can wrap: the product's shape is tested
	// against the cap, as Integers, before it is allocated.
	if _, ok := capShape([]int64{int64(rows), int64(cols)}); !ok {
		return TensorData{}, fmt.Errorf("mat-mul: a %dx%d product exceeds the cap of %d elements", rows, cols, maxMatrixElems)
	}
	result := make([]float64, rows*cols)
	for i := 0; i < rows; i++ {
		for j := 0; j < cols; j++ {
			sum := 0.0
			for k := 0; k < inner; k++ {
				sum += a.Data[i*inner+k] * b.Data[k*cols+j]
			}
			result[i*cols+j] = sum
		}
	}
	return TensorData{Shape: []int{rows, cols}, Data: result}, nil
}

func matDet(m TensorData) (float64, error) {
	if m.Rows() != m.Cols() {
		return 0, fmt.Errorf("det: not square (%dx%d)", m.Rows(), m.Cols())
	}
	n := m.Rows()
	// Copy data for in-place elimination
	a := make([]float64, len(m.Data))
	copy(a, m.Data)
	det := 1.0
	for i := 0; i < n; i++ {
		// Find pivot
		maxVal := math.Abs(a[i*n+i])
		maxRow := i
		for k := i + 1; k < n; k++ {
			if math.Abs(a[k*n+i]) > maxVal {
				maxVal = math.Abs(a[k*n+i])
				maxRow = k
			}
		}
		if maxVal < 1e-12 {
			return 0, nil // singular
		}
		if maxRow != i {
			for j := 0; j < n; j++ {
				a[i*n+j], a[maxRow*n+j] = a[maxRow*n+j], a[i*n+j]
			}
			det *= -1
		}
		det *= a[i*n+i]
		for k := i + 1; k < n; k++ {
			factor := a[k*n+i] / a[i*n+i]
			for j := i; j < n; j++ {
				a[k*n+j] -= factor * a[i*n+j]
			}
		}
	}
	return det, nil
}

// ToMap / ToList implement core.IdealConverter for
// the tensor kinds: ToList gives the nested row structure; ToMap gives
// {shape:[…] values:[flat]}.
func (tensorFormatBehavior) ToList(v core.Value) (core.Value, error) {
	t, ok := tensorPayload(v)
	if !ok {
		return core.NewList(nil), nil
	}
	var w core.ValueWalk
	view := tensorNested(&w, t, 0, 0, len(t.Data))
	if w.Over() {
		return core.Value{}, core.ValueTooDeep("convert")
	}
	return view, nil
}

func (tensorFormatBehavior) ToMap(v core.Value) (core.Value, error) {
	m := core.NewOrderedMap()
	t, ok := tensorPayload(v)
	if !ok {
		return core.NewMap(m), nil
	}
	shape := make([]core.Value, len(t.Shape))
	for i, d := range t.Shape {
		shape[i] = core.NewInteger(int64(d))
	}
	vals := make([]core.Value, len(t.Data))
	for i, d := range t.Data {
		vals[i] = core.NewFloat(d)
	}
	m.Set("shape", core.NewList(shape))
	m.Set("values", core.NewList(vals))
	return core.NewMap(m), nil
}

// tensorNested builds the nested-list view of t's [lo,hi) data slice for
// the dimension at the given axis. Rank-1 → flat list of Floats.
//
// It is a walk of the view on w: what a list holds is a level below it, so
// the numbers of a tensor ranked r sit r levels down. A rank past
// core.MaxValueDepth — a view nested past the bound, which a {shape data}
// map can make with a shape of ten thousand and one 1s — stops the walk
// (w.Over), and the lists it had not built are empty.
func tensorNested(w *core.ValueWalk, t TensorData, axis, lo, hi int) core.Value {
	if axis >= len(t.Shape)-1 {
		elems := make([]core.Value, 0, hi-lo)
		if hi > lo {
			if !w.Enter() {
				return core.NewList(nil)
			}
			for i := lo; i < hi; i++ {
				elems = append(elems, core.NewFloat(t.Data[i]))
			}
			w.Leave()
		}
		return core.NewList(elems)
	}
	dim := t.Shape[axis]
	if dim == 0 {
		return core.NewList(nil)
	}
	if !w.Enter() {
		return core.NewList(nil)
	}
	defer w.Leave()
	stride := (hi - lo) / dim
	rows := make([]core.Value, 0, dim)
	for i := 0; i < dim; i++ {
		rows = append(rows, tensorNested(w, t, axis+1, lo+i*stride, lo+(i+1)*stride))
	}
	return core.NewList(rows)
}
