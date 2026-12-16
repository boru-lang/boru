package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// tensorRegistry returns a registry with the boru:matrix module loaded
// and a parse func installed, so source-string programs can be run.
func tensorRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := newTestRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	if err := installExports(r, MatrixUtil()); err != nil {
		t.Fatal(err)
	}
	return r
}

// runTensorSrc parses and runs a boru source string.
func runTensorSrc(t *testing.T, r *core.Registry, src string) ([]core.Value, error) {
	t.Helper()
	values, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	return core.NewTop(r).Run(values)
}

// Importing boru:matrix registers the three tensor type-kinds, with
// Matrix and Vector refining Tensor. They are absent until imported.
func TestTensorIdeals_Registered(t *testing.T) {
	r := tensorRegistry(t)
	for _, name := range []string{"Tensor", "Matrix", "Vector"} {
		if r.Ideals.Get(name) == nil {
			t.Errorf("tensor Ideal %q not registered after import", name)
		}
	}
	tensor := r.Ideals.Get("Tensor")
	if m := r.Ideals.Get("Matrix"); m == nil || m.Refines != tensor {
		t.Error("Matrix should refine Tensor")
	}
	if v := r.Ideals.Get("Vector"); v == nil || v.Refines != tensor {
		t.Error("Vector should refine Tensor")
	}
	bare, err := newTestRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if bare.Ideals.Get("Tensor") != nil {
		t.Error("Tensor kind present without importing boru:matrix")
	}
}

func TestMake_Vector(t *testing.T) {
	r := tensorRegistry(t)
	res, err := runTensorSrc(t, r, "make MatrixUtil.Vector [1 2 3]")
	if err != nil {
		t.Fatal(err)
	}
	td := AsTensor(res[0])
	if td.Rank() != 1 || td.Rows() != 3 {
		t.Fatalf("got shape %v, want [3]", td.Shape)
	}
	if td.Data[0] != 1 || td.Data[2] != 3 {
		t.Errorf("data = %v, want [1 2 3]", td.Data)
	}
}

func TestMake_Matrix(t *testing.T) {
	r := tensorRegistry(t)
	res, err := runTensorSrc(t, r, "make MatrixUtil.Matrix [[1 2][3 4]]")
	if err != nil {
		t.Fatal(err)
	}
	td := AsTensor(res[0])
	if td.Rank() != 2 || td.Rows() != 2 || td.Cols() != 2 {
		t.Fatalf("got shape %v, want [2 2]", td.Shape)
	}
}

func TestMake_Tensor(t *testing.T) {
	r := tensorRegistry(t)
	// Nested-list form — the shape is inferred from the nesting.
	res, err := runTensorSrc(t, r, "make MatrixUtil.Tensor [[[1 2][3 4]][[5 6][7 8]]]")
	if err != nil {
		t.Fatal(err)
	}
	if td := AsTensor(res[0]); !shapeEqual(td.Shape, []int{2, 2, 2}) {
		t.Fatalf("nested form: got shape %v, want [2 2 2]", td.Shape)
	}
	// Explicit {shape data} map form.
	res, err = runTensorSrc(t, r, "make MatrixUtil.Tensor {shape:[2 3] data:[1 2 3 4 5 6]}")
	if err != nil {
		t.Fatal(err)
	}
	if td := AsTensor(res[0]); !shapeEqual(td.Shape, []int{2, 3}) {
		t.Fatalf("map form: got shape %v, want [2 3]", td.Shape)
	}
	// Ragged nested data is rejected.
	if _, err := runTensorSrc(t, r, "make MatrixUtil.Tensor [[1 2][3 4 5]]"); err == nil {
		t.Error("ragged tensor data should fail")
	}
}

// make Tensor's nested form reads its shape down the first sub-tensor of
// each level and holds it to the element cap before it reads a number.
// Lists that hold one sub-list many times over cost a handle a place:
// 2048 of 2048 of one list of 64 numbers is 2^28 elements, which were read
// until the process ran out of memory. They are refused, and a shared
// sub-list within the cap is read for each place it holds.
func TestMake_TensorNestedHeldToTheCap(t *testing.T) {
	nums := make([]core.Value, 64)
	for i := range nums {
		nums[i] = core.NewInteger(int64(i))
	}
	leaf := core.NewList(nums)
	times := func(v core.Value, n int) core.Value {
		vs := make([]core.Value, n)
		for i := range vs {
			vs[i] = v
		}
		return core.NewList(vs)
	}
	if _, _, err := flattenNested(times(times(leaf, 2048), 2048)); err == nil ||
		!strings.Contains(err.Error(), "make Tensor: shape 2048x2048x64 exceeds the cap of 134217728 elements") {
		t.Fatalf("2048 of 2048 of one list of 64: %v, want the cap refusal", err)
	}
	shape, flat, err := flattenNested(times(times(leaf, 3), 2))
	if err != nil || !shapeEqual(shape, []int{2, 3, 64}) || len(flat) != 2*3*64 {
		t.Fatalf("2 of 3 of one list of 64: %v, %d numbers / %v, want a 2x3x64 tensor", shape, len(flat), err)
	}
	for i, x := range flat {
		if x != float64(i%64) {
			t.Fatalf("number %d is %v, want %d: the shared list, in row-major order, in each place", i, x, i%64)
		}
	}
}

// Every sub-tensor must have the shape its level gives. A list whose
// length differs is refused before what it holds is read, at the level it
// is met; a sub-tensor deeper than its level is a list where a number
// belongs. A flex list that holds itself past its first element is read
// no deeper than the shape its first element gave.
func TestMake_TensorNestedRagged(t *testing.T) {
	r := tensorRegistry(t)
	self := core.NewFlexList(nil)
	fd, _ := core.AsFlexList(self)
	fd.Elems = append(fd.Elems, core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}), self)
	core.InstallDef(r, "l", self)
	for _, c := range []struct{ src, want string }{
		{"make MatrixUtil.Tensor [[1 2] [3 4 5]]", "make Tensor: ragged data — sub-tensor 1 has length 3, want 2"},
		{"make MatrixUtil.Tensor [[1 2] []]", "sub-tensor 1 has length 0, want 2"},
		{"make MatrixUtil.Tensor [[[1 2] [3 4]] [[5 6] [7]]]", "sub-tensor 1 has length 1, want 2"},
		{"make MatrixUtil.Tensor [[1 2] [[1 2] [3 4]]]", "make Tensor: element 0 is not a number"},
		{"make MatrixUtil.Tensor [[1 2] [3 [4]]]", "make Tensor: element 1 is not a number"},
		{"make MatrixUtil.Tensor [[1 2] 3]", "make Tensor: expected nested lists or a {shape data} map"},
		{"make MatrixUtil.Tensor l", "make Tensor: element 0 is not a number"},
	} {
		runTensorSrcErr(t, r, c.src, c.want)
	}
}

// `refine Matrix {rows cols}` constructs a shaped type that `make` checks
// data against.
func TestType_ShapedMatrix(t *testing.T) {
	r := tensorRegistry(t)
	res, err := runTensorSrc(t, r,
		"make (refine MatrixUtil.Matrix {rows:3 cols:3}) [[1 2 3][4 5 6][7 8 9]]")
	if err != nil {
		t.Fatalf("shaped make should succeed: %v", err)
	}
	if td := AsTensor(res[0]); !shapeEqual(td.Shape, []int{3, 3}) {
		t.Fatalf("got shape %v, want [3 3]", td.Shape)
	}
	// A shape mismatch against the constructed type is rejected.
	_, err = runTensorSrc(t, r,
		"make (refine MatrixUtil.Matrix {rows:3 cols:3}) [[1 2][3 4]]")
	if err == nil {
		t.Fatal("shape-mismatched make should fail")
	}
	if !strings.Contains(err.Error(), "does not match") {
		t.Errorf("error = %q, want a shape-mismatch message", err.Error())
	}
}

func TestType_ShapedVector(t *testing.T) {
	r := tensorRegistry(t)
	res, err := runTensorSrc(t, r, "make (refine MatrixUtil.Vector {len:5}) [1 2 3 4 5]")
	if err != nil {
		t.Fatalf("shaped vector make should succeed: %v", err)
	}
	if td := AsTensor(res[0]); !shapeEqual(td.Shape, []int{5}) {
		t.Fatalf("got shape %v, want [5]", td.Shape)
	}
	_, err = runTensorSrc(t, r, "make (refine MatrixUtil.Vector {len:3}) [1 2 3 4 5]")
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Errorf("length-mismatched vector make should fail with a shape error, got %v", err)
	}
}

// A constructed tensor type sits under the concrete tensor kind in
// the lattice; `typeof` is a single Parent hop, so it reports the
// kind name (Matrix here) — not "Type", which was the metatype-
// collapse era's answer for any type literal.
func TestTensorType_TypeofIsKind(t *testing.T) {
	r := tensorRegistry(t)
	res, err := runTensorSrc(t, r, "(refine MatrixUtil.Matrix {rows:2 cols:2}) typeof")
	if err != nil {
		t.Fatal(err)
	}
	if got := res[0].String(); got != "Matrix" {
		t.Errorf("typeof a constructed Matrix type = %q, want Matrix", got)
	}
}

// Matrix and Vector refine Tensor, so disabling the Tensor kind makes
// the whole family unavailable for dispatch.
func TestTensorIdeals_DisableBaseDisablesFamily(t *testing.T) {
	r := tensorRegistry(t)
	r.Ideals.Get("Tensor").Enabled = false
	_, err := runTensorSrc(t, r, "make MatrixUtil.Matrix [[1 2][3 4]]")
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Errorf("make MatrixUtil.Matrix with Tensor disabled: want a 'not available' error, got %v", err)
	}
	r.Ideals.Get("Tensor").Enabled = true
	if _, err := runTensorSrc(t, r, "make MatrixUtil.Matrix [[1 2][3 4]]"); err != nil {
		t.Errorf("make MatrixUtil.Matrix after re-enabling Tensor: %v", err)
	}
}

// A Matrix value satisfies `is Tensor` — Matrix is a lattice child of
// Tensor.
func TestMatrix_IsTensor(t *testing.T) {
	r := tensorRegistry(t)
	res, err := runTensorSrc(t, r, "make MatrixUtil.Matrix [[1 2][3 4]] is MatrixUtil.Tensor")
	if err != nil {
		t.Fatal(err)
	}
	if got := res[0].String(); got != "true" {
		t.Errorf("a made Matrix `is Tensor` = %q, want true", got)
	}
}

func TestTensor_Format(t *testing.T) {
	r := tensorRegistry(t)
	res, err := runTensorSrc(t, r, "make MatrixUtil.Matrix [[1 2 3][4 5 6]]")
	if err != nil {
		t.Fatal(err)
	}
	if got := res[0].String(); got != "Matrix(2x3)" {
		t.Errorf("Format = %q, want Matrix(2x3)", got)
	}
}
