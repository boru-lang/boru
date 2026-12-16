package modules

import (
	"math"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The matrix words test a size, an index or a shape as the Integer it is,
// and scalb holds its exponent before it becomes an int. Each made it an
// int first, and where an int has 32 bits an Integer past 2^31 wrapped:
// `MatrixUtil.row m 4294967296` answered row 0, `MatrixUtil.eye
// 4294967297` a 1x1 matrix, and `make MatrixUtil.Tensor {shape:
// [4294967297] data: [5]}` a tensor of one element. On every platform a
// size beside a 0 escaped the cap — `MatrixUtil.zeros 0 4294967296` was a
// matrix of 2^32 rows and no columns, and its product by one of no rows
// and 2^32 columns counted 2^64 elements in an int, allocated none, and
// ended the run with internal_error — and a shape whose element count
// wrapped to 0 made a tensor with no data, which `convert List` sized its
// lists from, asking for more memory than the machine had: the process
// ended. And scalb converted an exponent past an int's range as the
// platform pleased: `1.0 MathUtil.scalb 1e300` was 0.0 on amd64.
//
// The cases are the Integers an int of 32 bits cannot hold — 2^31, 2^32,
// 2^32+1, the ends of the Integer range, and their negatives — with one
// within bounds beside each, which answers as before. On a 64-bit
// platform they passed before but for the sizes beside a 0, the shapes
// past the cap and scalb's; `make test-32bit` runs them where an int has
// 32 bits.

// moduleIntegerCase is a program and its answer: the spelling of the one
// value it leaves, or the refusal whose text holds refused.
type moduleIntegerCase struct{ src, want, refused string }

// runModuleIntegerCases runs each case on a registry that has imported
// boru:matrix-util and boru:math-util, with m bound to [[1 2] [3 4]].
func runModuleIntegerCases(t *testing.T, cases []moduleIntegerCase) {
	t.Helper()
	r := moduleRegistry(t, MatrixUtil())
	if err := installExports(r, MathUtil()); err != nil {
		t.Fatal(err)
	}
	bindSrc(t, r, "m", "MatrixUtil.create [[1 2] [3 4]]")
	for _, c := range cases {
		got, err := runSrc(t, r, c.src)
		if c.refused != "" {
			if err == nil || !strings.Contains(err.Error(), c.refused) {
				t.Errorf("%s: %s / %v, want the refusal %q", c.src, formatResults(got), err, c.refused)
			}
			continue
		}
		if err != nil || formatResults(got) != c.want {
			t.Errorf("%s: %s / %v, want %s", c.src, formatResults(got), err, c.want)
		}
	}
}

func TestMatrixSizesAreTestedAsIntegers(t *testing.T) {
	runModuleIntegerCases(t, []moduleIntegerCase{
		{src: "MatrixUtil.zeros 3 2", want: "Matrix(2x3)"},
		{src: "MatrixUtil.zeros 0 3", want: "Matrix(3x0)"},
		{src: "MatrixUtil.zeros 0 2147483648", refused: "matrix: 2147483648x0 exceeds the cap of 134217728 elements"},
		{src: "MatrixUtil.zeros 0 4294967296", refused: "matrix: 4294967296x0 exceeds the cap"},
		{src: "MatrixUtil.zeros 4294967297 0", refused: "matrix: 0x4294967297 exceeds the cap"},
		{src: "MatrixUtil.zeros 0 9223372036854775807", refused: "exceeds the cap"},
		{src: "MatrixUtil.zeros 1 -4294967296", refused: "dimensions must be non-negative, got -4294967296x1"},
		{src: "MatrixUtil.zeros 0 -9223372036854775808", refused: "dimensions must be non-negative"},
		{src: "MatrixUtil.ones 1 1", want: "Matrix(1x1)"},
		{src: "MatrixUtil.ones 4294967297 1", refused: "matrix: 1x4294967297 exceeds the cap"},
		{src: "MatrixUtil.fill 1 2 2.0", want: "Matrix(1x2)"},
		{src: "MatrixUtil.fill 4294967297 1 2.0", refused: "matrix: 4294967297x1 exceeds the cap"},
		{src: "MatrixUtil.eye 2", want: "Matrix(2x2)"},
		{src: "MatrixUtil.eye 4294967296", refused: "matrix: 4294967296x4294967296 exceeds the cap"},
		{src: "MatrixUtil.eye 4294967297", refused: "exceeds the cap"},
		{src: "MatrixUtil.eye -4294967295", refused: "dimensions must be non-negative"},
	})
}

func TestMatrixIndexesAreTestedAsIntegers(t *testing.T) {
	runModuleIntegerCases(t, []moduleIntegerCase{
		{src: "MatrixUtil.row m 1", want: "[3.0 4.0]"},
		{src: "MatrixUtil.row m 2147483648", refused: "row: index 2147483648 out of bounds for 2 rows"},
		{src: "MatrixUtil.row m 4294967296", refused: "row: index 4294967296 out of bounds for 2 rows"},
		{src: "MatrixUtil.row m 4294967297", refused: "row: index 4294967297 out of bounds"},
		{src: "MatrixUtil.row m -4294967295", refused: "row: index -4294967295 out of bounds"},
		{src: "MatrixUtil.row m 9223372036854775807", refused: "out of bounds"},
		{src: "MatrixUtil.row m -9223372036854775808", refused: "out of bounds"},
		{src: "MatrixUtil.col m 1", want: "[2.0 4.0]"},
		{src: "MatrixUtil.col m 4294967297", refused: "col: index 4294967297 out of bounds for 2 cols"},
		{src: "MatrixUtil.col m -4294967296", refused: "col: index -4294967296 out of bounds"},
		{src: "MatrixUtil.elem m 0 1", want: "2.0"},
		{src: "MatrixUtil.elem m 4294967296 0", refused: "at: index (4294967296,0) out of bounds for 2x2 matrix"},
		{src: "MatrixUtil.elem m 0 4294967297", refused: "at: index (0,4294967297) out of bounds"},
	})
}

func TestTensorShapesAreTestedAsIntegers(t *testing.T) {
	runModuleIntegerCases(t, []moduleIntegerCase{
		{src: "make (refine MatrixUtil.Matrix {rows: 1 cols: 2}) [[1 2]]", want: "Matrix(1x2)"},
		{src: "refine MatrixUtil.Matrix {rows: 4294967297 cols: 2}", refused: "type Matrix: shape 4294967297x2 exceeds the cap of 134217728 elements"},
		{src: "refine MatrixUtil.Matrix {rows: 16384 cols: 16384}", refused: "type Matrix: shape 16384x16384 exceeds the cap"},
		{src: "refine MatrixUtil.Matrix {rows: 2 cols: 9223372036854775807}", refused: "exceeds the cap"},
		{src: "make (refine MatrixUtil.Vector {len: 3}) [1 2 3]", want: "Vector(3)"},
		{src: "refine MatrixUtil.Vector {len: 2147483648}", refused: "type Vector: shape 2147483648 exceeds the cap"},
		{src: "refine MatrixUtil.Vector {len: 4294967296}", refused: "exceeds the cap"},
		{src: "make (refine MatrixUtil.Tensor {shape: [1 2]}) [[1 2]]", want: "Tensor(1x2)"},
		{src: "refine MatrixUtil.Tensor {shape: [2 4294967297]}", refused: "type Tensor: shape 2x4294967297 exceeds the cap"},
		{src: "make MatrixUtil.Tensor {shape: [1] data: [5]}", want: "Tensor(1)"},
		{src: "make MatrixUtil.Tensor {shape: [4294967297] data: [5]}", refused: "type Tensor: shape 4294967297 exceeds the cap"},
		{src: "make MatrixUtil.Tensor {shape: [4294967296 4294967296] data: []}", refused: "type Tensor: shape 4294967296x4294967296 exceeds the cap"},
		{src: "make MatrixUtil.Tensor {shape: [9223372036854775807 2] data: []}", refused: "exceeds the cap"},
	})
}

func TestMatrixProductsAreTestedAsIntegers(t *testing.T) {
	runModuleIntegerCases(t, []moduleIntegerCase{
		{src: "MatrixUtil.mat-mul (MatrixUtil.zeros 3 0) (MatrixUtil.zeros 0 2)", want: "Matrix(2x3)"},
		{src: "MatrixUtil.mat-mul (MatrixUtil.zeros 16384 0) (MatrixUtil.zeros 0 16384)", refused: "mat-mul: a 16384x16384 product exceeds the cap of 134217728 elements"},
	})
	// create's rows can be one list many times over: 65536 of one row of
	// 65536 is 2^32 elements, which an int of 32 bits counts as none, and
	// it is refused before any is allocated.
	row := make([]core.Value, 1<<16)
	for i := range row {
		row[i] = core.NewInteger(1)
	}
	one := core.NewList(row)
	rows := make([]core.Value, 1<<16)
	for i := range rows {
		rows[i] = one
	}
	if _, err := matrixFromRows(core.NewList(rows)); err == nil ||
		!strings.Contains(err.Error(), "make: 65536x65536 exceeds the cap of 134217728 elements") {
		t.Errorf("matrixFromRows(65536 of one row of 65536) = %v, want the cap refusal", err)
	}
	if td, err := matrixFromRows(core.NewList(rows[:2])); err != nil || !shapeEqual(td.Shape, []int{2, 1 << 16}) {
		t.Errorf("matrixFromRows(2 of one row of 65536) = %v / %v, want a 2x65536 matrix", td.Shape, err)
	}
}

func TestScalbExponentIsHeld(t *testing.T) {
	runModuleIntegerCases(t, []moduleIntegerCase{
		{src: "3.0 MathUtil.scalb 4", want: "48.0"},
		{src: "3.0 MathUtil.scalb 4.7", want: "48.0"},
		{src: "1.0 MathUtil.scalb -2", want: "0.25"},
		{src: "1.0 MathUtil.scalb 2147483648", want: "inf"},
		{src: "1.0 MathUtil.scalb 4294967297", want: "inf"},
		{src: "1.0 MathUtil.scalb 9223372036854775807", want: "inf"},
		{src: "1.0 MathUtil.scalb -4294967296", want: "0.0"},
		{src: "1.0 MathUtil.scalb -9223372036854775808", want: "0.0"},
		{src: "1.0 MathUtil.scalb 1e300", want: "inf"},
		{src: "-1.0 MathUtil.scalb 1e300", want: "-inf"},
		{src: "0.0 MathUtil.scalb 1e300", want: "0.0"},
		{src: "1.0 MathUtil.scalb inf", want: "inf"},
		{src: "1.0 MathUtil.scalb (0.0 sub inf)", want: "0.0"},
		{src: "1.0 MathUtil.scalb nan", want: "nan"},
	})
	for _, c := range []struct {
		n   float64
		exp int
		ok  bool
	}{
		{4.7, 4, true},
		{-4.7, -4, true},
		{scalbLimit, scalbLimit, true},
		{scalbLimit + 1, scalbLimit, true},
		{-1e300, -scalbLimit, true},
		{math.Inf(1), scalbLimit, true},
		{math.Inf(-1), -scalbLimit, true},
		{math.NaN(), 0, false},
	} {
		if exp, ok := scalbExponent(c.n); exp != c.exp || ok != c.ok {
			t.Errorf("scalbExponent(%v) = %d, %v, want %d, %v", c.n, exp, ok, c.exp, c.ok)
		}
	}
	// The bound changes no answer: every finite x has saturated by it.
	for _, x := range []float64{math.SmallestNonzeroFloat64, 1, math.MaxFloat64} {
		if math.Ldexp(x, scalbLimit) != math.Inf(1) || math.Ldexp(x, -scalbLimit) != 0 {
			t.Errorf("Ldexp(%v, ±%d) = %v, %v, want +Inf and 0", x, scalbLimit, math.Ldexp(x, scalbLimit), math.Ldexp(x, -scalbLimit))
		}
	}
}
