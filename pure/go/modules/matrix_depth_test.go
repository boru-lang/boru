package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// depthNestList is the integer 1 inside levels lists: a value whose
// integer is levels deep.
func depthNestList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// depthSelfList is a flex list that holds itself as its one element.
func depthSelfList() core.Value {
	self := core.NewFlexList(nil)
	fd, _ := core.AsFlexList(self)
	fd.Elems = append(fd.Elems, self)
	return self
}

// refusedOnce asserts err is the depth refusal, unwrapped, counted once
// since before.
func refusedOnce(t *testing.T, what string, err error, before uint64) {
	t.Helper()
	if !core.IsValueTooDeep(err) {
		t.Fatalf("%s: %v, want the refusal, unwrapped", what, err)
	}
	if n := core.ValueDepthRefusals() - before; n != 1 {
		t.Fatalf("%s: the refusal is counted once, counted %d", what, n)
	}
}

// make Tensor reads nested lists a sub-tensor at a time, and a leaf's
// numbers a level below it: lists that end at the bound make a tensor of
// that rank; lists a level or two deeper, and a list that holds itself,
// are refused. The list view of a tensor holds its numbers as deep as its
// rank: a rank at the bound converts; a rank past it is refused, and
// convert raises the refusal as it is.
func TestTensorDepth(t *testing.T) {
	shape, _, err := flattenNested(depthNestList(core.MaxValueDepth))
	if err != nil || len(shape) != core.MaxValueDepth {
		t.Fatalf("lists that end at the bound: rank %d, %v", len(shape), err)
	}
	for name, v := range map[string]core.Value{
		"numbers a level past the bound": depthNestList(core.MaxValueDepth + 1),
		"lists past the bound":           depthNestList(core.MaxValueDepth + 2),
		"a list that holds itself":       depthSelfList(),
	} {
		before := core.ValueDepthRefusals()
		_, _, err := flattenNested(v)
		refusedOnce(t, name, err, before)
	}
	r := tensorRegistry(t)
	tt := MintTensorTypes(r)
	ones := func(n int) []int {
		s := make([]int, n)
		for i := range s {
			s[i] = 1
		}
		return s
	}
	view, err := (tensorFormatBehavior{}).ToList(tensorValue(tt.Tensor, TensorData{Shape: ones(core.MaxValueDepth), Data: []float64{5}}))
	if err != nil || !core.IsConcrete(&view) {
		t.Fatalf("the view of a tensor ranked at the bound: %v", err)
	}
	for _, rank := range []int{core.MaxValueDepth + 1, core.MaxValueDepth + 2} {
		before := core.ValueDepthRefusals()
		_, err := (tensorFormatBehavior{}).ToList(tensorValue(tt.Tensor, TensorData{Shape: ones(rank), Data: []float64{5}}))
		refusedOnce(t, "the view of a tensor ranked past the bound", err, before)
	}
	// Through the words: make refuses a list that holds itself, and convert
	// raises a too-deep view's refusal as it is, not as a convert_error.
	core.InstallDef(r, "l", depthSelfList())
	if _, err := runTensorSrc(t, r, `make MatrixUtil.Tensor l`); !isRefusal(err) {
		t.Fatalf("make Tensor of a list that holds itself: %v, want the refusal", err)
	}
	shapeList := make([]core.Value, 10001)
	for i := range shapeList {
		shapeList[i] = core.NewInteger(1)
	}
	core.InstallDef(r, "ones", core.NewList(shapeList))
	_, err = runTensorSrc(t, r, `convert List (make MatrixUtil.Tensor {shape: ones data: [5]})`)
	if !isRefusal(err) || strings.Contains(err.Error(), "convert_error") {
		t.Fatalf("convert List of a tensor ranked past the bound: %v, want the refusal as it is", err)
	}
}

// isRefusal reports whether err is the depth refusal, as itself or as the
// evaluation_limit error it surfaces as.
func isRefusal(err error) bool {
	return err != nil && (core.IsValueTooDeep(err) || strings.Contains(err.Error(), "evaluation_limit"))
}

// The matrix-size inner native reports rows*cols. It is registered on the
// module's home but not exported (the core `size` word answers for a
// tensor, ADR-001), so only a direct call reaches its handler.
func TestMatrixSizeHandler(t *testing.T) {
	r := testRegistry(t)
	tt := MintTensorTypes(r)
	n := findNativeWave3(t, matrixNatives(tt), "matrix-size")
	mat := tensorValue(tt.Matrix, TensorData{Shape: []int{2, 3}, Data: make([]float64, 6)})
	out, herr := w4Handler(t, n, 0, r, mat)
	if herr != nil {
		t.Fatalf("matrix-size: %v", herr)
	}
	if got, gerr := out[0].AsConcreteInteger(); gerr != nil || got != 6 {
		t.Errorf("matrix-size of 2x3 = %v (err %v), want 6", out[0], gerr)
	}
}

// matrixFromRows refuses a row past the first that is not a list (row 0
// is a list, row 1 a scalar).
func TestMatrixFromRowsRowNotList(t *testing.T) {
	rows := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		core.NewInteger(3),
	})
	if _, err := matrixFromRows(rows); err == nil ||
		!strings.Contains(err.Error(), "row 1 is not a list") {
		t.Errorf("matrixFromRows with scalar row: got %v, want 'row 1 is not a list'", err)
	}
}
