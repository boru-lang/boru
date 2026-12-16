package modules

import (
	"math"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// matrixRegistry returns a registry with the boru:matrix module loaded.
func matrixRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := newTestRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := installExports(r, MatrixUtil()); err != nil {
		t.Fatal(err)
	}
	return r
}

// matGet is a shorthand: ( matrix get <word> )
func matGet(word string) []core.Value {
	return []core.Value{
		core.NewWord("MatrixUtil"), core.NewWord("dot"), core.NewWord(word),
	}
}

// matTT recovers the module instance's minted tensor types from the
// installed MatrixUtil export map — the exported type literals ARE the
// nodes by value — so test-constructed tensors carry the SAME type
// identity as module-produced ones and dispatch the module words.
func matTT(t *testing.T, r *core.Registry) TensorModuleTypes {
	t.Helper()
	v, ok := r.Defs.Top("MatrixUtil")
	if !ok {
		t.Fatal("MatrixUtil exports not installed")
	}
	m, _ := core.AsMap(v)
	get := func(key string) *core.Type {
		lv, ok := m.Get(key)
		if !ok {
			t.Fatalf("missing type export %s", key)
		}
		node := lv
		return &node
	}
	return TensorModuleTypes{Tensor: get("Tensor"), Matrix: get("Matrix"), Vector: get("Vector")}
}

// testTensorTypes mints a standalone tensor-type set for tests that
// only inspect constructed TensorData values (no module-word
// dispatch). Consistent within one call.
func testTensorTypes(t *testing.T) TensorModuleTypes {
	t.Helper()
	r, err := newTestRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return MintTensorTypes(r)
}

// --- Module structure ---

func TestMatrixModuleExports(t *testing.T) {
	r, err := newTestRegistry()
	if err != nil {
		t.Fatal(err)
	}
	desc, err := MatrixUtil().Build(r)
	if err != nil {
		t.Fatal(err)
	}
	matExport, ok := desc.Exports["MatrixUtil"]
	if !ok {
		t.Fatal("expected 'matrix' export")
	}
	expected := []string{
		"create", "zeros", "ones", "eye", "fill",
		"rows", "cols",
		"elem", "row", "col",
		"mat-add", "mat-sub", "mat-mul", "scale", "mat-emul",
		"transpose", "values",
		"sum", "tr", "det",
		"dot",
	}
	for _, name := range expected {
		if _, ok := matExport.Get(name); !ok {
			t.Errorf("expected %q in matrix export map", name)
		}
	}
}

// TestTensorSize covers the Sizer behaviour: the kernel `size` word
// (core.SizeOf) reports a tensor's entry count.
func TestTensorSize(t *testing.T) {
	tt := testTensorTypes(t)
	m := tensorValue(tt.Matrix, TensorData{Shape: []int{2, 3}, Data: []float64{1, 2, 3, 4, 5, 6}})
	if got := core.SizeOf(m); got != 6 {
		t.Errorf("SizeOf(2x3 matrix) = %d, want 6", got)
	}
	v := tensorValue(tt.Vector, TensorData{Shape: []int{4}, Data: []float64{1, 2, 3, 4}})
	if got := core.SizeOf(v); got != 4 {
		t.Errorf("SizeOf(vector of 4) = %d, want 4", got)
	}
}

// --- Construction: MatrixUtil.eye ---

func TestMatrixEye(t *testing.T) {
	r := matrixRegistry(t)
	// 3 MatrixUtil.eye → 3x3 identity
	input := append([]core.Value{core.NewInteger(3)}, matGet("eye")...)
	result := runBoru(t, r, input)
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	m := AsTensor(result[0])
	if m.Rows() != 3 || m.Cols() != 3 {
		t.Fatalf("expected 3x3, got %dx%d", m.Rows(), m.Cols())
	}
	// Check diagonal is 1, off-diagonal is 0
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			val := m.Data[i*3+j]
			if i == j && val != 1.0 {
				t.Errorf("eye[%d][%d] = %v, want 1.0", i, j, val)
			}
			if i != j && val != 0.0 {
				t.Errorf("eye[%d][%d] = %v, want 0.0", i, j, val)
			}
		}
	}
}

// --- Construction: MatrixUtil.zeros ---

func TestMatrixZeros(t *testing.T) {
	r := matrixRegistry(t)
	input := append([]core.Value{core.NewInteger(2), core.NewInteger(3)}, matGet("zeros")...)
	result := runBoru(t, r, input)
	m := AsTensor(result[0])
	if m.Rows() != 2 || m.Cols() != 3 {
		t.Fatalf("expected 2x3, got %dx%d", m.Rows(), m.Cols())
	}
	for i, v := range m.Data {
		if v != 0.0 {
			t.Errorf("zeros[%d] = %v, want 0.0", i, v)
		}
	}
}

// --- Construction: MatrixUtil.ones ---

func TestMatrixOnes(t *testing.T) {
	r := matrixRegistry(t)
	input := append([]core.Value{core.NewInteger(2), core.NewInteger(2)}, matGet("ones")...)
	result := runBoru(t, r, input)
	m := AsTensor(result[0])
	for i, v := range m.Data {
		if v != 1.0 {
			t.Errorf("ones[%d] = %v, want 1.0", i, v)
		}
	}
}

// --- Shape ---

func TestMatrixRows(t *testing.T) {
	r := matrixRegistry(t)
	mat := matTT(t, r).newMatrix(2, 3, make([]float64, 6))
	input := append([]core.Value{mat}, matGet("rows")...)
	result := runBoru(t, r, input)
	v, _ := core.AsInteger(result[0])
	if v != 2 {
		t.Errorf("rows = %v, want 2", result[0])
	}
}

func TestMatrixCols(t *testing.T) {
	r := matrixRegistry(t)
	mat := matTT(t, r).newMatrix(2, 3, make([]float64, 6))
	input := append([]core.Value{mat}, matGet("cols")...)
	result := runBoru(t, r, input)
	v, _ := core.AsInteger(result[0])
	if v != 3 {
		t.Errorf("cols = %v, want 3", result[0])
	}
}

// The core `size` word reports a matrix's entry count via the Sizer
// behavior — there is no MatrixUtil.size export (ADR-001: it would only
// shadow the core word).
func TestMatrixSize(t *testing.T) {
	r := matrixRegistry(t)
	mat := matTT(t, r).newMatrix(2, 3, make([]float64, 6))
	input := append([]core.Value{mat}, core.NewWord("size"))
	result := runBoru(t, r, input)
	v, _ := core.AsInteger(result[0])
	if v != 6 {
		t.Errorf("size = %v, want 6", result[0])
	}
}

// --- Access ---

func TestMatrixAt(t *testing.T) {
	r := matrixRegistry(t)
	// 2x2 matrix: [[1,2],[3,4]]
	mat := matTT(t, r).newMatrix(2, 2, []float64{1, 2, 3, 4})
	// mat 1 0 MatrixUtil.at → element at row 1, col 0 = 3
	input := append([]core.Value{mat, core.NewInteger(1), core.NewInteger(0)}, matGet("elem")...)
	result := runBoru(t, r, input)
	v, _ := core.AsNumber(result[0])
	if v != 3.0 {
		t.Errorf("at(1,0) = %v, want 3.0", result[0])
	}
}

func TestMatrixRow(t *testing.T) {
	r := matrixRegistry(t)
	mat := matTT(t, r).newMatrix(2, 3, []float64{1, 2, 3, 4, 5, 6})
	// mat 1 MatrixUtil.row → [4, 5, 6]
	input := append([]core.Value{mat, core.NewInteger(1)}, matGet("row")...)
	result := runBoru(t, r, input)
	list, _ := core.AsList(result[0])
	if list.Len() != 3 {
		t.Fatalf("row length = %d, want 3", list.Len())
	}
	v0, _ := core.AsNumber(list.Get(0))
	v1, _ := core.AsNumber(list.Get(1))
	v2, _ := core.AsNumber(list.Get(2))
	if v0 != 4.0 || v1 != 5.0 || v2 != 6.0 {
		t.Errorf("row(1) = %v, want [4,5,6]", result[0])
	}
}

func TestMatrixCol(t *testing.T) {
	r := matrixRegistry(t)
	mat := matTT(t, r).newMatrix(2, 3, []float64{1, 2, 3, 4, 5, 6})
	// mat 1 MatrixUtil.col → [2, 5]
	input := append([]core.Value{mat, core.NewInteger(1)}, matGet("col")...)
	result := runBoru(t, r, input)
	list, _ := core.AsList(result[0])
	if list.Len() != 2 {
		t.Fatalf("col length = %d, want 2", list.Len())
	}
	v0, _ := core.AsNumber(list.Get(0))
	v1, _ := core.AsNumber(list.Get(1))
	if v0 != 2.0 || v1 != 5.0 {
		t.Errorf("col(1) = %v, want [2,5]", result[0])
	}
}

// --- Arithmetic ---

func TestMatrixScale(t *testing.T) {
	r := matrixRegistry(t)
	mat := matTT(t, r).newMatrix(2, 2, []float64{1, 2, 3, 4})
	input := append([]core.Value{mat, core.NewInteger(3)}, matGet("scale")...)
	result := runBoru(t, r, input)
	m := AsTensor(result[0])
	expected := []float64{3, 6, 9, 12}
	for i, v := range m.Data {
		if v != expected[i] {
			t.Errorf("scale[%d] = %v, want %v", i, v, expected[i])
		}
	}
}

func TestMatrixAdd(t *testing.T) {
	r := matrixRegistry(t)
	a := matTT(t, r).newMatrix(2, 2, []float64{1, 2, 3, 4})
	b := matTT(t, r).newMatrix(2, 2, []float64{10, 20, 30, 40})
	input := append([]core.Value{a, b}, matGet("mat-add")...)
	result := runBoru(t, r, input)
	m := AsTensor(result[0])
	expected := []float64{11, 22, 33, 44}
	for i, v := range m.Data {
		if v != expected[i] {
			t.Errorf("mat-add[%d] = %v, want %v", i, v, expected[i])
		}
	}
}

func TestMatrixMul(t *testing.T) {
	r := matrixRegistry(t)
	// [[1,2],[3,4]] * [[5,6],[7,8]] = [[19,22],[43,50]]
	a := matTT(t, r).newMatrix(2, 2, []float64{1, 2, 3, 4})
	b := matTT(t, r).newMatrix(2, 2, []float64{5, 6, 7, 8})
	input := append([]core.Value{a, b}, matGet("mat-mul")...)
	result := runBoru(t, r, input)
	m := AsTensor(result[0])
	expected := []float64{19, 22, 43, 50}
	for i, v := range m.Data {
		if v != expected[i] {
			t.Errorf("mat-mul[%d] = %v, want %v", i, v, expected[i])
		}
	}
}

func TestMatrixMulRectangular(t *testing.T) {
	r := matrixRegistry(t)
	// 2x3 * 3x1 = 2x1
	a := matTT(t, r).newMatrix(2, 3, []float64{1, 2, 3, 4, 5, 6})
	b := matTT(t, r).newMatrix(3, 1, []float64{1, 1, 1})
	input := append([]core.Value{a, b}, matGet("mat-mul")...)
	result := runBoru(t, r, input)
	m := AsTensor(result[0])
	if m.Rows() != 2 || m.Cols() != 1 {
		t.Fatalf("expected 2x1, got %dx%d", m.Rows(), m.Cols())
	}
	if m.Data[0] != 6.0 || m.Data[1] != 15.0 {
		t.Errorf("mat-mul result = %v, want [6, 15]", m.Data)
	}
}

// --- Transform ---

func TestMatrixTranspose(t *testing.T) {
	r := matrixRegistry(t)
	// [[1,2,3],[4,5,6]] → [[1,4],[2,5],[3,6]]
	mat := matTT(t, r).newMatrix(2, 3, []float64{1, 2, 3, 4, 5, 6})
	input := append([]core.Value{mat}, matGet("transpose")...)
	result := runBoru(t, r, input)
	m := AsTensor(result[0])
	if m.Rows() != 3 || m.Cols() != 2 {
		t.Fatalf("expected 3x2, got %dx%d", m.Rows(), m.Cols())
	}
	expected := []float64{1, 4, 2, 5, 3, 6}
	for i, v := range m.Data {
		if v != expected[i] {
			t.Errorf("transpose[%d] = %v, want %v", i, v, expected[i])
		}
	}
}

// MatrixUtil.values returns the row-major list of entries. Named `values`,
// not `flatten`, so it does not shadow the core flatten word (ADR-001).
func TestMatrixValues(t *testing.T) {
	r := matrixRegistry(t)
	mat := matTT(t, r).newMatrix(2, 2, []float64{1, 2, 3, 4})
	input := append([]core.Value{mat}, matGet("values")...)
	result := runBoru(t, r, input)
	list, _ := core.AsList(result[0])
	if list.Len() != 4 {
		t.Fatalf("values length = %d, want 4", list.Len())
	}
	for i := 0; i < 4; i++ {
		v, _ := core.AsNumber(list.Get(i))
		if v != float64(i+1) {
			t.Errorf("values[%d] = %v, want %v", i, v, float64(i+1))
		}
	}
}

// --- Aggregation ---

func TestMatrixSum(t *testing.T) {
	r := matrixRegistry(t)
	mat := matTT(t, r).newMatrix(2, 2, []float64{1, 2, 3, 4})
	input := append([]core.Value{mat}, matGet("sum")...)
	result := runBoru(t, r, input)
	v, _ := core.AsNumber(result[0])
	if v != 10.0 {
		t.Errorf("sum = %v, want 10.0", result[0])
	}
}

func TestMatrixTrace(t *testing.T) {
	r := matrixRegistry(t)
	// trace([[1,2],[3,4]]) = 1+4 = 5
	mat := matTT(t, r).newMatrix(2, 2, []float64{1, 2, 3, 4})
	input := append([]core.Value{mat}, matGet("tr")...)
	result := runBoru(t, r, input)
	v, _ := core.AsNumber(result[0])
	if v != 5.0 {
		t.Errorf("trace = %v, want 5.0", result[0])
	}
}

func TestMatrixDet(t *testing.T) {
	r := matrixRegistry(t)
	// det([[1,2],[3,4]]) = 1*4 - 2*3 = -2
	mat := matTT(t, r).newMatrix(2, 2, []float64{1, 2, 3, 4})
	input := append([]core.Value{mat}, matGet("det")...)
	result := runBoru(t, r, input)
	v, _ := core.AsNumber(result[0])
	if math.Abs(v-(-2.0)) > 1e-10 {
		t.Errorf("det = %v, want -2.0", result[0])
	}
}

func TestMatrixDet3x3(t *testing.T) {
	r := matrixRegistry(t)
	// det([[6,1,1],[4,-2,5],[2,8,7]]) = 6(-2*7-5*8) - 1(4*7-5*2) + 1(4*8-(-2)*2)
	// = 6(-14-40) - 1(28-10) + 1(32+4) = 6(-54) - 18 + 36 = -324-18+36 = -306
	mat := matTT(t, r).newMatrix(3, 3, []float64{6, 1, 1, 4, -2, 5, 2, 8, 7})
	input := append([]core.Value{mat}, matGet("det")...)
	result := runBoru(t, r, input)
	v, _ := core.AsNumber(result[0])
	if math.Abs(v-(-306.0)) > 1e-6 {
		t.Errorf("det = %v, want -306.0", result[0])
	}
}

func TestMatrixDetIdentity(t *testing.T) {
	r := matrixRegistry(t)
	// det(I) = 1
	input := append([]core.Value{core.NewInteger(4)}, matGet("eye")...)
	eye := runBoru(t, r, input)
	input2 := append([]core.Value{eye[0]}, matGet("det")...)
	result := runBoru(t, r, input2)
	v, _ := core.AsNumber(result[0])
	if math.Abs(v-1.0) > 1e-10 {
		t.Errorf("det(I) = %v, want 1.0", result[0])
	}
}

// --- Vector ---

func TestMatrixDot(t *testing.T) {
	r := matrixRegistry(t)
	a := core.NewList([]core.Value{core.NewFloat(1), core.NewFloat(2), core.NewFloat(3)})
	b := core.NewList([]core.Value{core.NewFloat(4), core.NewFloat(5), core.NewFloat(6)})
	// [1,2,3] . [4,5,6] = 4+10+18 = 32
	input := append([]core.Value{a, b}, matGet("dot")...)
	result := runBoru(t, r, input)
	v, _ := core.AsNumber(result[0])
	if v != 32.0 {
		t.Errorf("dot = %v, want 32.0", result[0])
	}
}

// --- MatrixUtil.make from list of rows ---

func TestMatrixMakeFromRows(t *testing.T) {
	r := matrixRegistry(t)
	rows := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewInteger(3), core.NewInteger(4)}),
	})
	input := append([]core.Value{rows}, matGet("create")...)
	result := runBoru(t, r, input)
	m := AsTensor(result[0])
	if m.Rows() != 2 || m.Cols() != 2 {
		t.Fatalf("expected 2x2, got %dx%d", m.Rows(), m.Cols())
	}
	expected := []float64{1, 2, 3, 4}
	for i, v := range m.Data {
		if v != expected[i] {
			t.Errorf("make[%d] = %v, want %v", i, v, expected[i])
		}
	}
}

// --- Identity multiplication ---

func TestMatrixMulIdentity(t *testing.T) {
	r := matrixRegistry(t)
	a := matTT(t, r).newMatrix(2, 2, []float64{1, 2, 3, 4})
	eye := matTT(t, r).newMatrix(2, 2, []float64{1, 0, 0, 1})
	input := append([]core.Value{a, eye}, matGet("mat-mul")...)
	result := runBoru(t, r, input)
	m := AsTensor(result[0])
	expected := []float64{1, 2, 3, 4}
	for i, v := range m.Data {
		if v != expected[i] {
			t.Errorf("A*I[%d] = %v, want %v", i, v, expected[i])
		}
	}
}

// TestValidDims pins the matrix-constructor dimension guard: negative,
// overflowing, and oversized dimensions return errors instead of
// panicking in make([]float64, …) or allocating gigabytes (see ADR-005),
// and the sizes are tested as the Integers they are, so one past 2^31 is
// refused where an int has 32 bits as it is everywhere else.
func TestValidDims(t *testing.T) {
	if rows, cols, err := validDims(3, 4); err != nil || rows != 3 || cols != 4 {
		t.Errorf("validDims(3,4) = %d, %d, %v, want 3, 4, nil", rows, cols, err)
	}
	if rows, cols, err := validDims(0, 0); err != nil || rows != 0 || cols != 0 {
		t.Errorf("validDims(0,0) = %d, %d, %v, want 0, 0, nil", rows, cols, err)
	}
	if rows, cols, err := validDims(0, maxMatrixElems); err != nil || rows != 0 || cols != maxMatrixElems {
		t.Errorf("validDims(0,cap) = %d, %d, %v, want 0, cap, nil", rows, cols, err)
	}
	for _, d := range [][2]int64{{-1, 5}, {5, -1}, {-3, -3}, {-1 << 32, 1}, {math.MinInt64, 0}} {
		if _, _, err := validDims(d[0], d[1]); err == nil || !strings.Contains(err.Error(), "non-negative") {
			t.Errorf("validDims(%d,%d) = %v, want the non-negative refusal", d[0], d[1], err)
		}
	}
	// Past the cap: the product, and a size past it beside a 0 — no
	// elements, but a size no int of 32 bits holds.
	for _, d := range [][2]int64{{100000, 100000}, {1 << 40, 1 << 40}, {1 << 32, 0}, {0, maxMatrixElems + 1}, {math.MaxInt64, math.MaxInt64}} {
		if _, _, err := validDims(d[0], d[1]); err == nil || !strings.Contains(err.Error(), "exceeds the cap") {
			t.Errorf("validDims(%d,%d) = %v, want the cap refusal", d[0], d[1], err)
		}
	}
}

// TestMatrixConstructorsRejectBadDims drives the guard through the real
// words and asserts a negative dimension returns an error rather than
// reaching the panicking make([]float64, neg) path.
func TestMatrixConstructorsRejectBadDims(t *testing.T) {
	r := matrixRegistry(t)
	cases := []struct {
		word string
		args []core.Value
	}{
		{"zeros", []core.Value{core.NewInteger(5), core.NewInteger(-1)}},
		{"ones", []core.Value{core.NewInteger(-2), core.NewInteger(5)}},
		{"eye", []core.Value{core.NewInteger(-3)}},
	}
	for _, tc := range cases {
		input := append(append([]core.Value{}, tc.args...), matGet(tc.word)...)
		e := core.New(r)
		if _, err := e.Run(input); err == nil {
			t.Errorf("MatrixUtil.%s with negative dim: expected error, got nil", tc.word)
		}
	}
}
