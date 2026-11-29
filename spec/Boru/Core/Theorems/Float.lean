/-
  Boru.Core.Theorems.Float — a Float through the core.

  A Float is a binary64. It is WRITTEN with a point, always — a whole
  Float is no Integer's text — in full across the everyday magnitudes
  and with an exponent outside them, and its text is the shortest that
  reads back as the same Float. It is READ, where `make` converts a
  text, the way Go's `strconv.ParseFloat` reads one: a decimal, an
  exponent, a hexadecimal mantissa with a binary exponent, an
  underscore between two digits, and the words `inf`, `infinity` and
  `nan`; the nearest Float is the answer, ties to even, and a text
  beyond the largest Float is refused where one below the smallest is
  zero.

  This file states: the forms a text is read in, and the rounding; what
  `make` does with a Float and with a text — to a Float, to an Integer,
  to a String; a Float under a newtype; a Float as a parameter's
  pattern; and what a NaN, the infinities and the two zeros are to the
  equalities, the order, the unifier and a bounded type.

  Three things the kernel does that the rule does not say are stated
  here as the kernel has them, and marked: NUR512 (a bounded scalar's
  membership is asked of the total order, so a NaN is a member of every
  `gt` and the negative zero is no member of `gte 0.0`), NUR513 (`make
  Number` of a text is always an Integer) and NUR508's second cause (an
  enumeration that holds a NaN is sorted and loses its repeats).

  Discharged by `native_decide` over the stated domains: the reader and
  `make` directly, and the machine over the corpus fixture.
-/
import Boru.Core.Theorems.Record
import Boru.Core.Theorems.Bounded
import Boru.Core.Theorems.Enum

namespace Boru.Core.FloatThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.Equal
open Boru.Core.Record (mk)
open Boru.Core.EqualThm (flt nan int quot)

def TNumber : TypeId := "Scalar/Number"
def inf : Value := flt "inf"
def ninf : Value := flt "-inf"
/-- A text read as a Float, and the Float written back. -/
def rd (text : String) : Option String := (F64.parseGo text).map F64.canon
/-- `make Float text`. -/
def mkF (text : String) : Except String Value := mk (.typeLit TFloat) (.str text)
/-- `make Integer text`. -/
def mkI (text : String) : Except String Value := mk (.typeLit TInteger) (.str text)
def F : TypeId := mintedPath TFloat "F" 1
def M : TypeId := mintedPath TNumber "M" 1
def N : TypeId := mintedPath TInteger "N" 1

/-! ## A text read as a Float -/

/-- A DECIMAL IS THE FLOAT IT NAMES. Digits, a point, digits — either
    run of digits may be left out, not both — and an optional sign; an
    exponent, in either letter case and signed, scales by a power of
    ten. Leading zeros are no part of the number. A text that is not of
    this form is no Float: a second point, a second exponent, an
    exponent with no digits, a blank, a comma. -/
theorem a_decimal_is_the_float_it_names :
    rd "1.5" = some "1.5" ∧ rd "2" = some "2.0" ∧ rd "+1.5" = some "1.5" ∧ rd "-7.25" = some "-7.25" ∧
    rd ".5" = some "0.5" ∧ rd "5." = some "5.0" ∧ rd "00012" = some "12.0" ∧ rd "-0" = some "-0.0" ∧
    rd "1e3" = some "1000.0" ∧ rd "1E-2" = some "0.01" ∧ rd "1e+5" = some "100000.0" ∧
    rd "0.1e1" = some "1.0" ∧
    ([".", "", "+", "-", "1e", "1e+", "1e5e5", "1.5.5", "x", "1,5", " 1", "1 ", "--1", "true"].all
      fun t => (F64.parseGo t).isNone) = true := by
  native_decide

/-- AN UNDERSCORE STANDS ONLY BETWEEN TWO DIGITS — in the mantissa or in
    the exponent — or between a `0x` and a digit: one at a time, not
    first, not last, not beside the point or the exponent's letter. -/
theorem an_underscore_stands_only_between_digits :
    rd "1_000.5" = some "1000.5" ∧ rd "1e1_0" = some "10000000000.0" ∧ rd "0_1.5" = some "1.5" ∧
    rd "0x_1p0" = some "1.0" ∧ rd "0x1_0p0" = some "16.0" ∧
    (["1__0", "_1", "1_", "1_.5", "1._5", "1_e5", "1e_5", "_"].all
      fun t => (F64.parseGo t).isNone) = true := by
  native_decide

/-- A HEXADECIMAL MANTISSA TAKES A BINARY EXPONENT, which is required:
    `0x`, hexadecimal digits with an optional point, then `p` and a
    signed decimal power of two. A hexadecimal integer — no `p` — is no
    Float's text, and neither is another base's prefix. -/
theorem a_hexadecimal_mantissa_takes_a_binary_exponent :
    rd "0x1p4" = some "16.0" ∧ rd "0X1.8P1" = some "3.0" ∧ rd "0x.8p0" = some "0.5" ∧
    rd "-0x1p-2" = some "-0.25" ∧ rd "0x1P+3" = some "8.0" ∧ rd "0xAp0" = some "10.0" ∧
    rd "0x1e2p0" = some "482.0" ∧
    (["0x1p", "0x10", "0x", "0xp1", "0x1.8", "0b1", "0o7"].all
      fun t => (F64.parseGo t).isNone) = true := by
  native_decide

/-- THREE WORDS ARE READ, in any letter case: `inf` and `infinity`, with
    either sign or none, and `nan`, with none. A word cut short, or
    run on, is no word. -/
theorem three_words_are_read :
    rd "inf" = some "inf" ∧ rd "+INF" = some "inf" ∧ rd "-inf" = some "-inf" ∧
    rd "Infinity" = some "inf" ∧ rd "-INFINITY" = some "-inf" ∧
    rd "nan" = some "nan" ∧ rd "NaN" = some "nan" ∧
    (F64.parseGo "nan").map F64.isNaN = some true ∧
    (["-nan", "+nan", "infin", "in", "nane", "infinityy"].all
      fun t => (F64.parseGo t).isNone) = true := by
  native_decide

/-- Floats across the range, by what they are written as. -/
def samples : List String :=
  ["0.0", "-0.0", "1.0", "1.5", "0.1", "0.30000000000000004", "100000.0", "123456789012345680.0",
   "0.00001", "1e-11", "1e+21", "100000000000000000000.0", "5e-324", "2.2250738585072014e-308",
   "1.7976931348623157e+308", "-7.25", "9007199254740992.0", "inf", "-inf"]

/-- THE NEAREST FLOAT IS THE ANSWER, TIES TO EVEN — and what a Float is
    written as reads back as that Float. A longer spelling of one Float
    is the same Float; a whole number a Float cannot hold goes to its
    even neighbour; and a hexadecimal mantissa with more bits than a
    Float has is rounded the same way. -/
theorem the_nearest_float_ties_to_even :
    rd "0.1" = some "0.1" ∧ rd "0.10000000000000000555" = some "0.1" ∧
    rd "0.30000000000000004" = some "0.30000000000000004" ∧
    rd "9007199254740993" = some "9007199254740992.0" ∧
    rd "9007199254740995" = some "9007199254740996.0" ∧
    rd "0x0.0000000000001p0" = some "2.220446049250313e-16" ∧
    F64.parseGo "1" = some ⟨0x3FF0000000000000⟩ ∧
    (samples.all fun s => rd s == some s) = true := by
  native_decide

/-- BEYOND THE LARGEST FLOAT A TEXT IS REFUSED, AND BELOW THE SMALLEST
    IT IS ZERO. The largest is read; half a step past it — in decimal
    or in hexadecimal — is no Float, where the WORD `inf` is one. The
    smallest above zero is read, anything from half of it up rounds to
    it, and anything below is zero, with its sign. -/
theorem beyond_the_range_is_refused_and_below_it_is_zero :
    rd "1.7976931348623157e308" = some "1.7976931348623157e+308" ∧
    rd "0x1.fffffffffffff7p1023" = some "1.7976931348623157e+308" ∧
    (["1.7976931348623159e308", "1e400", "-1e400", "0x1p1024", "0x1.fffffffffffff8p1023",
      "1e10000000000"].all fun t => (F64.parseGo t).isNone) = true ∧
    rd "4.9e-324" = some "5e-324" ∧ rd "2.5e-324" = some "5e-324" ∧ rd "0x1p-1074" = some "5e-324" ∧
    rd "0x1.8p-1075" = some "5e-324" ∧
    rd "2.4e-324" = some "0.0" ∧ rd "0x1p-1075" = some "0.0" ∧ rd "1e-400" = some "0.0" ∧
    rd "-1e-400" = some "-0.0" ∧ rd "1e-10000000000" = some "0.0" ∧ rd "0e10000000000" = some "0.0" := by
  native_decide

/-! ## `make` and a Float -/

/-- `make Float` READS A TEXT AS THE FLOAT IT NAMES, and converts any
    other value through its text: an Integer is the Float of its
    digits, an atom whose name reads as a number is that number, and a
    Boolean, `none`, a list and a type's name are no number. A Float is
    itself. -/
theorem make_reads_a_float :
    (mkF "1.5" == .ok (flt "1.5") && mkF "0x1.8p1" == .ok (flt "3.0") && mkF "1_000.5" == .ok (flt "1000.5") &&
     mkF "inf" == .ok inf && mkF "-Infinity" == .ok ninf && mkF "NaN" == .ok nan &&
     mkF "x" == .error "type_error" && mkF "" == .error "type_error" && mkF "1e400" == .error "type_error" &&
     mk (.typeLit TFloat) (flt "1.5") == .ok (flt "1.5") &&
     mk (.typeLit TFloat) (int 1) == .ok (flt "1.0") &&
     mk (.typeLit TFloat) (int (-7)) == .ok (flt "-7.0") &&
     mk (.typeLit TFloat) (.atom "inf") == .ok inf &&
     mk (.typeLit TFloat) (.bool true) == .error "type_error" &&
     mk (.typeLit TFloat) .none == .error "type_error" &&
     mk (.typeLit TFloat) (quot [int 1]) == .error "type_error" &&
     mk (.typeLit TFloat) (.typeLit TFloat) == .error "type_error" &&
     -- the operands may stand either way round
     mk (int 1) (.typeLit TFloat) == .ok (flt "1.0")) = true := by
  native_decide

/-- AN INTEGER FROM A TEXT IS ITS DIGITS — OR, WHERE THE TEXT IS NO PLAIN
    INTEGER, THE WHOLE PART OF THE FLOAT IT READS AS, toward zero. Digits
    never go through a Float, so the largest Integer, and a whole number
    no Float can hold, are read exactly; with a point the same number
    goes through one and is its even neighbour. One below the smallest
    Integer reads as a Float that rounds to the smallest, and is it. A
    text beyond a Float's range is no number.

    Not stated: a Float with no whole part within sixty-four bits — too
    large, an infinity, a NaN — which the kernel answers with what the
    processor's conversion leaves (NUR452). -/
theorem an_integer_from_a_text_is_its_digits_or_a_floats_whole_part :
    (mkI "42" == .ok (int 42) && mkI "1.99" == .ok (int 1) && mkI "-1.99" == .ok (int (-1)) &&
     mkI "0.999999" == .ok (int 0) && mkI "1e3" == .ok (int 1000) && mkI "2.5e2" == .ok (int 250) &&
     mkI "1_000" == .ok (int 1000) && mkI "0x1p4" == .ok (int 16) && mkI "0x10" == .error "type_error" &&
     mkI "9223372036854775807" == .ok (int 9223372036854775807) &&
     mkI "-9223372036854775808" == .ok (int (-9223372036854775808)) &&
     mkI "-9223372036854775809" == .ok (int (-9223372036854775808)) &&
     mkI "9007199254740993" == .ok (int 9007199254740993) &&
     mkI "9007199254740993.0" == .ok (int 9007199254740992) &&
     mkI "9.2e18" == .ok (int 9200000000000000000) && mkI "0x1p62" == .ok (int 4611686018427387904) &&
     mkI "-0x1p63" == .ok (int (-9223372036854775808)) &&
     mkI "1e400" == .error "type_error" && mkI "1e-400" == .ok (int 0) && mkI "x" == .error "type_error" &&
     (["1e19", "9.3e18", "-9.3e18", "0x1p63", "9223372036854775808", "9223372036854775806.5", "inf",
       "-inf", "nan"].all fun t => mkI t == .error "unmodelled") &&
     -- a Float handed as itself is cut the same way: through its text
     mk (.typeLit TInteger) (flt "2.5") == .ok (int 2) &&
     mk (.typeLit TInteger) (flt "-2.5") == .ok (int (-2)) &&
     mk (.typeLit TInteger) (flt "-0.0") == .ok (int 0) &&
     mk (.typeLit TInteger) (flt "123456789012345678.0") == .ok (int 123456789012345680) &&
     mk (.typeLit TInteger) inf == .error "unmodelled") = true := by
  native_decide

/-- A FLOAT'S TEXT IS HOW IT IS WRITTEN IN SOURCE: always with a point,
    the shortest digits that read back, in full from a ten-billionth up
    to a sextillion and with an exponent outside; a NaN and an infinity
    are the words that read as them. So a Float made a String and back
    is the Float it was. An atom is named by the text; and a Float's
    truth is that it is not zero — either zero is false, a NaN true. -/
theorem a_floats_text_is_its_source_form :
    ((samples.all fun s => mk (.typeLit TString) (flt s) == .ok (.str s)) &&
     mk (.typeLit TString) nan == .ok (.str "nan") &&
     (samples.all fun s =>
        match mk (.typeLit TString) (flt s) with
        | .ok t => mk (.typeLit TFloat) t == .ok (flt s)
        | .error _ => false) &&
     mk (.typeLit TAtom) (flt "1.5") == .ok (.atom "1.5") &&
     mk (.typeLit TBoolean) (flt "1.5") == .ok (.bool true) &&
     mk (.typeLit TBoolean) (flt "0.0") == .ok (.bool false) &&
     mk (.typeLit TBoolean) (flt "-0.0") == .ok (.bool false) &&
     mk (.typeLit TBoolean) nan == .ok (.bool true) &&
     valToString (flt "1.0") == "1.0" && valToString inf == "inf") = true := by
  native_decide

/-- A FLOAT AND A NEWTYPE. Made a newtype of Float, a source is converted
    to a Float and tagged; it prints as the Float it holds, and its text
    is the Float's. Made a newtype of Integer a Float is cut, then
    tagged. A Float is a Number already, so under a newtype of Number it
    is tagged as it is — and there nothing renders it (NUR428): it
    prints as the engine's debug print has it, the newtype's name around
    Go's `%v` of the payload, and that print is its text, which is no
    number. -/
theorem a_float_and_a_newtype :
    (mk (.newtype F) (flt "0.5") == .ok (.tagged F (flt "0.5")) &&
     mk (.newtype F) (int 1) == .ok (.tagged F (flt "1.0")) &&
     mk (.newtype F) (.str "0x1.8p1") == .ok (.tagged F (flt "3.0")) &&
     mk (.newtype F) (.str "x") == .error "type_error" &&
     canon (.tagged F (flt "0.5")) == "0.5" &&
     mk (.typeLit TString) (.tagged F (flt "2.5")) == .ok (.str "2.5") &&
     mk (.typeLit TInteger) (.tagged F (flt "7.9")) == .ok (int 7) &&
     mk (.typeLit TNumber) (.tagged F (flt "7.9")) == .ok (.tagged F (flt "7.9")) &&
     mk (.newtype N) (flt "1.5") == .ok (.tagged N (int 1)) &&
     mk (.typeLit TFloat) (.tagged N (int 7)) == .ok (flt "7.0") &&
     mk (.newtype M) (flt "1.5") == .ok (.tagged M (flt "1.5")) &&
     canon (.tagged M (flt "1.5")) == "M({1.5})" &&
     canon (.tagged M (flt "1000000.0")) == "M({1e+06})" &&
     canon (.tagged M (flt "0.00001")) == "M({1e-05})" &&
     canon (.tagged M (flt "-0.0")) == "M({-0})" &&
     canon (.tagged M nan) == "M({NaN})" && canon (.tagged M ninf) == "M({-Inf})" &&
     mk (.typeLit TString) (.tagged M (flt "1.5")) == .ok (.str "M({1.5})") &&
     mk (.typeLit TFloat) (.tagged M (int 1)) == .error "type_error" &&
     mk (.typeLit TInteger) (.tagged M (flt "1.5")) == .error "type_error") = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR513): `make Number` OF A TEXT IS ALWAYS AN
    INTEGER. The conversion to `Number` is the conversion to `Integer`,
    so a text that names a Float is cut — where the same Float handed
    as itself is a Number already and is kept, and `make Float` of the
    same text is the Float. A newtype of Number the same. -/
theorem nur513_make_number_of_a_text_is_always_an_integer :
    (mk (.typeLit TNumber) (.str "1.5") == .ok (int 1) &&
     mk (.typeLit TNumber) (.str "1e3") == .ok (int 1000) &&
     mk (.typeLit TNumber) (flt "1.5") == .ok (flt "1.5") &&
     mkF "1.5" == .ok (flt "1.5") &&
     mk (.newtype M) (.str "7.5") == .ok (.tagged M (int 7)) &&
     mk (.newtype M) (flt "7.5") == .ok (.tagged M (flt "7.5"))) = true := by
  native_decide

/-! ## A Float as a declaration -/

/-- `; def h ( fn [[param] [ret] [n]] ) ;`. -/
def defH (param : Value) (ret : Value) : List Value :=
  [.endMark, w "def", w "h", .openParen, w "fn", quot [quot [param], quot [ret], quot [w "n"]],
   .closeParen, .endMark]
def lit (v : Value) : Value := .pairs [("n", v)]

/-- A FLOAT WRITTEN WHERE A TYPE GOES IS A PATTERN. The slot is `Float`,
    and only that Float is taken: not another, not the Integer of the
    same magnitude — and an Integer pattern takes no Float. The two
    zeros are two patterns. An optional slot left out is the type's zero
    value, which the pattern is asked about like any other. A Float
    written as a RETURN is a pattern too. -/
theorem a_float_as_a_declaration_is_a_pattern :
    ((match FnSpec.resolveSigType {} (flt "1.5") with
      | .ok (t, some p) => t == TFloat && p == flt "1.5"
      | _ => false) &&
     out (defH (lit (flt "1.5")) (w "Any") ++ [w "h", flt "1.5"]) == "1.5" &&
     out (defH (lit (flt "1.5")) (w "Any") ++ [w "h", flt "2.5"]) == "ERROR:signature_error" &&
     out (defH (lit (flt "1.5")) (w "Any") ++ [w "h", int 1]) == "ERROR:signature_error" &&
     out (defH (lit (flt "1.0")) (w "Any") ++ [w "h", int 1]) == "ERROR:signature_error" &&
     out (defH (lit (int 1)) (w "Any") ++ [w "h", flt "1.0"]) == "ERROR:signature_error" &&
     out (defH (lit (flt "0.0")) (w "Any") ++ [w "h", flt "-0.0"]) == "ERROR:signature_error" &&
     out (defH (lit (flt "-0.0")) (w "Any") ++ [w "h", flt "0.0"]) == "ERROR:signature_error" &&
     out (defH (.pairs [("n?", flt "1.5")]) (w "Any") ++ [w "h"]) == "ERROR:signature_error" &&
     out (defH (.pairs [("n?", flt "0.0")]) (w "Any") ++ [w "h"]) == "0.0" &&
     out (defH (w "n:Float") (flt "2.5") ++ [w "h", flt "2.5"]) == "2.5" &&
     out (defH (w "n:Float") (flt "2.5") ++ [w "h", flt "1.5"]) == "ERROR:type_error" &&
     out (defH (w "n:Float") (w "Integer") ++ [w "h", flt "1.5"]) == "ERROR:type_error" &&
     out (defH (w "n:Float") (w "Number") ++ [w "h", flt "1.5"]) == "1.5") = true := by
  native_decide

/-! ## A NaN, the infinities and the two zeros -/

def above (b : Value) (incl : Bool) : Value := .bounded TFloat (some b) incl none false
def below (b : Value) (incl : Bool) : Value := .bounded TFloat none false (some b) incl

/-- A NaN IS EQUAL TO NOTHING AND ORDERED WITH ITSELF. Exact and deep
    equality answer false for a NaN against itself; the order ties it
    with itself and puts it above the infinity. The infinities are
    equal to themselves, and at the two ends of the order. The two
    zeros are equal, and the order has the negative one first.
    UNIFICATION is neither: a NaN meets a NaN, the two zeros do not
    meet, and an Integer does not meet the Float of its magnitude,
    which the order ties it with. -/
theorem a_nan_is_equal_to_nothing_and_ordered_with_itself :
    exactEqual nan nan = some false ∧ deepEqual 8 nan nan = false ∧
    deepEqual 8 (quot [nan]) (quot [nan]) = false ∧
    totalCompare nan nan = 0 ∧ totalCompare nan inf = 1 ∧
    exactEqual inf inf = some true ∧ exactEqual inf ninf = some false ∧
    totalCompare inf (flt "1.5") = 1 ∧ totalCompare ninf (flt "-1000000.0") = -1 ∧
    exactEqual (flt "0.0") (flt "-0.0") = some true ∧ totalCompare (flt "0.0") (flt "-0.0") = 1 ∧
    totalCompare (int 1) (flt "1.0") = 0 ∧
    (unify nan nan == some nan) = true ∧ (unify nan (.typeLit TFloat) == some nan) = true ∧
    (unify (flt "0.0") (flt "-0.0") == none) = true ∧ (unify (flt "1.0") (int 1) == none) = true ∧
    (unify (.negation nan) nan == none) = true ∧
    (unify (.negation nan) (flt "1.5") == some (flt "1.5")) = true ∧
    (unify (.negation (flt "0.0")) (flt "-0.0") == some (flt "-0.0")) = true := by
  native_decide

/-- A BOUNDED FLOAT. A bound that is a Float bounds Floats; a Float
    within the bounds is a member, the bound itself only of an inclusive
    one, and an Integer of none. An infinity is a bound, and a member,
    like any other Float. -/
theorem a_bounded_float :
    ((unify (above (flt "1.5") false) (flt "2.5") == some (flt "2.5")) &&
     (unify (above (flt "1.5") false) (flt "1.5") == none) &&
     (unify (above (flt "1.5") true) (flt "1.5") == some (flt "1.5")) &&
     (unify (above (flt "1.5") false) (int 2) == none) &&
     (unify (above (flt "1.5") false) inf == some inf) &&
     (unify (below (flt "1.5") false) ninf == some ninf) &&
     (unify (above ninf true) (flt "1.5") == some (flt "1.5")) &&
     (unify (above (flt "1.5") false) (below (flt "9.5") false)
        == some (.bounded TFloat (some (flt "1.5")) false (some (flt "9.5")) false)) &&
     canon (above (flt "1.5") false) == "(Float gt 1.5)" &&
     out [w "gtq", flt "1.5", .typeLit TFloat] == "(Float gt 1.5)" &&
     out [w "betweenq", flt "-0.0", flt "0.0", .typeLit TFloat] == "(Float gte -0.0 lte 0.0)" &&
     out [w "betweenq", flt "0.0", flt "-0.0", .typeLit TFloat] == "Never") = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR512): A BOUNDED SCALAR'S MEMBERSHIP IS ASKED
    OF THE TOTAL ORDER, not of the comparison the type is written with.
    The order puts a NaN above everything and the negative zero below
    the positive one — so a NaN is a member of every `gt` and `gte`, of
    no `lt`, `lte` or range, and of an `lt`'s complement; nothing is
    above a NaN bound, and a NaN is within an inclusive one; and the
    negative zero is a member of `lt 0.0` and no member of `gte 0.0`,
    though exact equality has the two zeros equal. -/
theorem nur512_a_bounded_scalars_membership_is_the_total_orders :
    ((unify (above (flt "1.5") false) nan == some nan) &&
     (unify (above ninf true) nan == some nan) &&
     (unify (below (flt "1.5") false) nan == none) &&
     (unify (below inf true) nan == none) &&
     (unify (.bounded TFloat (some (flt "0.0")) true (some (flt "9.5")) true) nan == none) &&
     (unify (negateType (below (flt "1.5") false)) nan == some nan) &&
     (unify (above nan false) inf == none) &&
     (unify (above nan true) nan == some nan) &&
     (unify (below (flt "0.0") false) (flt "-0.0") == some (flt "-0.0")) &&
     (unify (above (flt "0.0") true) (flt "-0.0") == none) &&
     (unify (above (flt "-0.0") true) (flt "0.0") == some (flt "0.0")) &&
     exactEqual (flt "0.0") (flt "-0.0") == some true &&
     -- two bounds that meet at the zeros: empty one way round, the two
     -- zeros the other
     (unify (above (flt "0.0") true) (below (flt "-0.0") true) == none) &&
     (unify (above (flt "-0.0") true) (below (flt "0.0") true)
        == some (.bounded TFloat (some (flt "-0.0")) true (some (flt "0.0")) true))) = true := by
  native_decide

/-- `( enumq [elems] )` — the list a pending one, whose elements are
    evaluated — and `( makeq Float 'text' )`, as tokens. -/
def enumq (elems : List Value) : List Value := [.openParen, w "enumq", .list elems true, .closeParen]
def made (text : String) : Value := .parenExpr [w "makeq", .typeLit TFloat, .str text]

/-- AS THE KERNEL HAS IT (NUR508, its second cause): AN ENUMERATION THAT
    HOLDS A NaN IS SORTED AND LOSES ITS REPEATS. An enumeration keeps
    the order and the repeats it was written with unless resolving it
    "changed" an alternative — and that is asked by exact equality,
    which a NaN fails against itself. So the one that holds a NaN is
    reduced as a plain union is, by the order, which ties two NaNs. One
    that holds an infinity stands as written; and so does one whose NaN
    is under a newtype of `Number`, where it is read as zero (NUR505)
    and is equal to itself. -/
theorem nur508_an_enumeration_that_holds_a_nan_is_reduced :
    equalToItself nan = false ∧ equalToItself inf = true ∧ equalToItself (int 1) = true ∧
    equalToItself (.tagged F nan) = false ∧ equalToItself (.tagged M nan) = true ∧
    out (enumq [int 2, made "inf", int 1]) = "2 tor inf tor 1" ∧
    out (enumq [int 2, made "nan", int 1]) = "1 tor 2 tor nan" ∧
    out (enumq [int 2, made "nan", int 1, made "nan"]) = "1 tor 2 tor nan" ∧
    (unify (resolveWordsDeep (.enumOf [int 2, nan, int 1])) nan == some nan) = true ∧
    (resolveWordsDeep (.enumOf [int 2, .tagged M nan, int 1])
       == .enumOf [int 2, .tagged M nan, int 1]) = true := by
  native_decide

end Boru.Core.FloatThm
