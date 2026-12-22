package format

import (
	"errors"
	"fmt"
	"math"
	"strings"

	csvpkg "github.com/tabnas/csv/go"
	jsonic "github.com/tabnas/jsonic/go"
	multisource "github.com/tabnas/multisource/go"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// Format encodes and decodes file content for a named representation
// (text, json, csv, …). The kernel has no knowledge of file formats: a
// host keeps a table of them, by name, and its words look a format up
// there (lang's `read` and `write`, through its formats capability).
// DefaultFormats is the table the package offers.
type Format interface {
	Decode(content string) ([]core.Value, error)
	Encode(v core.Value) (string, error)
}

// DecodeOpter is an optional extension of Format: a decoder that accepts
// parser options. A reader prefers DecodeOpts when the format implements
// it and the caller supplied options (lang's `read` does), otherwise it
// falls back to Decode. The built-in encodable formats (text/json/csv/…)
// implement only Format and are unaffected.
type DecodeOpter interface {
	DecodeOpts(content string, opts map[string]any) ([]core.Value, error)
}

// ReadOnlyFormat marks a Format whose Encode is unsupported — parser-backed
// formats are decode-only. A writer consults this marker (NOT by executing
// Encode, which could run arbitrary host-side work) to reject an explicit
// read-only format: lang's `write` refuses `{fmt:…}` naming one.
// TabnasFormat implements it; a host's own decode-only format can too.
type ReadOnlyFormat interface {
	ReadOnly() bool
}

// readOnlyError is the sentinel wrapped by parser-backed formats whose
// Encode is not supported. IsReadOnlyFormatErr detects it so a writer can
// surface a clean message. It is a type, not a variable, so the package
// builds nothing when it initialises.
type readOnlyError struct{}

func (readOnlyError) Error() string { return "format is read-only" }

// IsReadOnlyFormatErr reports whether err is (or wraps) the read-only
// sentinel returned by a parser-backed format's Encode.
func IsReadOnlyFormatErr(err error) bool {
	return errors.Is(err, readOnlyError{})
}

// TabnasFormat wraps one TabnasKind (see tabnas.go) as a read-only Format.
// Decode / DecodeOpts run the tabnas decoder + converter; Encode always
// errors with the read-only sentinel — the tabnas family is parse-only, so
// write cannot serialise back through these formats.
type TabnasFormat struct {
	Kind TabnasKind
}

func (f *TabnasFormat) Decode(content string) ([]core.Value, error) {
	return f.DecodeOpts(content, nil)
}

func (f *TabnasFormat) DecodeOpts(content string, opts map[string]any) ([]core.Value, error) {
	v, err := f.Kind.Parse(content, opts)
	if err != nil {
		return nil, fmt.Errorf("%s: %s", f.Kind.Name, pure.FirstCleanLine(err.Error()))
	}
	out, err := f.Kind.Convert(v)
	if err != nil {
		return nil, err
	}
	return []core.Value{out}, nil
}

func (f *TabnasFormat) Encode(core.Value) (string, error) {
	return "", fmt.Errorf("format %q is %w", f.Kind.Name, readOnlyError{})
}

// ReadOnly reports that the tabnas family is decode-only, letting write
// reject an explicit {fmt:…} without invoking Encode (see ReadOnlyFormat).
func (f *TabnasFormat) ReadOnly() bool { return true }

// TextFormat handles plain text (no parsing).
type TextFormat struct{}

func (f *TextFormat) Decode(content string) ([]core.Value, error) {
	return []core.Value{core.NewString(content)}, nil
}

func (f *TextFormat) Encode(v core.Value) (string, error) {
	if v.Parent().ConformsTo(core.TString) {
		_as0, _ := core.AsString(v)
		return _as0, nil
	}
	return v.String(), nil
}

// JSONFormat handles strict JSON via jsonic.Parse (standard JSON is valid jsonic).
type JSONFormat struct{}

func (f *JSONFormat) Decode(content string) ([]core.Value, error) {
	result, err := parser.SafeParse(content)
	if err != nil {
		return nil, fmt.Errorf("invalid json: %w", err)
	}
	v, err := pure.JsonicToValue(result)
	if err != nil {
		return nil, err
	}
	return []core.Value{v}, nil
}

func (f *JSONFormat) Encode(v core.Value) (string, error) {
	return encodeJSON(v, nil) // canonical walk-based json encoder (emit.go)
}

// JsonicFormat handles relaxed JSON (unquoted keys, trailing commas, etc.).
// When a Resolver is set, the multisource plugin is enabled so that
// @"path" references in .jsonic files are resolved and merged. The
// resolver is the host's: it reads what the host lets a program read
// (lang gives each read one over the file access of the run that reads),
// and with none an @"path" reference is not resolved at all, so the
// format reads nothing but the text it is given.
type JsonicFormat struct {
	Resolver multisource.Resolver
}

func (f *JsonicFormat) Decode(content string) ([]core.Value, error) {
	j := parser.SafeMake()
	if f.Resolver != nil {
		// The multisource plugin installs on a parser its host builds (it
		// has no constructor of its own since tabnas/multisource v0.7): the
		// same default instance, with the plugin resolving @"path" through
		// f.Resolver. Make is documented concurrent-safe, so this needs no
		// locking wrapper (ADR-014).
		if err := j.Use(multisource.MultiSource, map[string]any{"resolver": f.Resolver}); err != nil { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
			return nil, fmt.Errorf("invalid jsonic: %w", err)
		}
	}
	result, err := j.Parse(content)
	if err != nil {
		return nil, fmt.Errorf("invalid jsonic: %w", err)
	}
	if result == nil {
		return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
	}
	v, err := pure.JsonicToValue(result)
	if err != nil {
		return nil, err
	}
	return []core.Value{v}, nil
}

func (f *JsonicFormat) Encode(v core.Value) (string, error) {
	return encodeJSON(v, nil) // compact json (jsonic file writes are valid json)
}

// LinesFormat splits/joins on newlines, producing/consuming a list of strings.
type LinesFormat struct{}

func (f *LinesFormat) Decode(content string) ([]core.Value, error) {
	lines := strings.Split(content, "\n")
	elems := make([]core.Value, len(lines))
	for i, line := range lines {
		elems[i] = core.NewString(line)
	}
	return []core.Value{core.NewList(elems)}, nil
}

func (f *LinesFormat) Encode(v core.Value) (string, error) {
	if v.Parent().ConformsTo(core.TList) {
		if elems, err := core.AsMutableList(v); err == nil {
			parts := make([]string, len(elems))
			for i, e := range elems {
				if e.Parent().ConformsTo(core.TString) {
					_as1, _ := core.AsString(e)
					parts[i] = _as1
				} else {
					parts[i] = e.String()
				}
			}
			return strings.Join(parts, "\n"), nil
		}
	}
	return v.String(), nil
}

// CSVFormat parses CSV content into a table value.
// The first row is treated as column headers, producing a table type
// where each row is a record with those column names as fields.
type CSVFormat struct{}

func (f *CSVFormat) Decode(content string) ([]core.Value, error) {
	return decodeDelimited(content, ",")
}

func (f *CSVFormat) Encode(v core.Value) (string, error) {
	return encodeDelimited(v, ",")
}

// TSVFormat parses TSV (tab-separated) content into a table value.
type TSVFormat struct{}

func (f *TSVFormat) Decode(content string) ([]core.Value, error) {
	return decodeDelimited(content, "\t")
}

func (f *TSVFormat) Encode(v core.Value) (string, error) {
	return encodeDelimited(v, "\t")
}

// decodeDelimited parses CSV/TSV content into a table value.
// The first row is used as column headers. Each subsequent row becomes
// a record (map) keyed by those headers. The result is wrapped in a
// table type whose record schema has all-string fields.
func decodeDelimited(content string, sep string) ([]core.Value, error) {
	return decodeDelimitedWith(csvpkg.Csv, content, sep)
}

// decodeDelimitedWith is decodeDelimited with the CSV grammar's installer
// given. The installer never fails on the constant options here, but the
// third-party plugin owns that guarantee, not this package, so the error
// arm stays; the tests reach it with an installer that declines
// (design/TEST-SEAMS.10.md), where a package variable to swap would be
// state the package keeps.
func decodeDelimitedWith(configure func(*jsonic.Jsonic, map[string]any) error, content, sep string) ([]core.Value, error) {
	// tabnas/csv is a jsonic plugin (not a standalone Parse like jsonicjs/csv):
	// configure a jsonic instance with the CSV grammar, then parse. object:false
	// + header:false yields raw rows ([]any of []any), matching the previous
	// CsvOptions{Object:false, Header:false, Field:{Separation:sep}}.
	j := parser.SafeMake()
	if err := configure(j, map[string]any{
		"object": false,
		"header": false,
		// number/value coercion OFF: keep field text literal, matching the
		// legacy jsonicjs/csv behaviour (decodeDelimited builds an all-String
		// record schema; numeric typing is the caller's concern) — without
		// number/value, "30" stays the String "30" rather than the Integer 30.
		//
		// NB: the tabnas/csv `strict` flag (which would also keep a
		// jsonic-shaped field like "{x:1}" literal instead of parsing it to a
		// map) is deliberately NOT set — with strict:true the plugin
		// infinite-loops on ordinary CSV (see decodeDelimited tests). A
		// jsonic-shaped cell is the rare case and degrades to its string form
		// in the conversion loop below, which is acceptable.
		"number": false,
		"value":  false,
		"field":  map[string]any{"separation": sep},
	}); err != nil {
		return nil, fmt.Errorf("csv: %w", err)
	}
	parsed, err := j.Parse(content)
	if err != nil {
		return nil, fmt.Errorf("csv: %w", err)
	}
	records, _ := parsed.([]any)
	return []core.Value{convertDelimitedRecords(records)}, nil
}

// convertDelimitedRecords converts the parsed row-of-rows shape into the
// table value decodeDelimited returns: the first row is the header, each
// later row a record keyed by those headers. A missing/empty header or an
// empty record set yields an empty list; a non-slice data row is skipped.
func convertDelimitedRecords(records []any) core.Value {
	if len(records) == 0 {
		return core.NewList([]core.Value{})
	}

	// First row is the header.
	headerRow, ok := records[0].([]any)
	if !ok || len(headerRow) == 0 {
		return core.NewList([]core.Value{})
	}

	columns := make([]string, len(headerRow))
	for i, h := range headerRow {
		columns[i] = strings.TrimSpace(fmt.Sprintf("%v", h))
	}

	// Build the record type schema (all fields are string type).
	fields := core.NewOrderedMap()
	for _, col := range columns {
		fields.Set(col, core.NewTypeLiteral(core.TString))
	}
	recType := core.RecordTypeInfo{Fields: fields}

	// Convert each data row into a boru map value.
	rows := make([]core.Value, 0, len(records)-1)
	for _, rec := range records[1:] {
		arr, ok := rec.([]any)
		if !ok {
			continue
		}
		om := core.NewOrderedMap()
		for i, col := range columns {
			if i < len(arr) {
				om.Set(col, delimitedCellValue(arr[i]))
			} else {
				om.Set(col, core.NewString(""))
			}
		}
		rows = append(rows, core.NewMap(om))
	}

	// Return a table value: list with TableData holding both schema and rows.
	return core.NewValueRaw(core.TList, core.TableData{
		Record: recType,
		Rows:   rows,
	})
}

// delimitedCellValue converts one parsed CSV/TSV cell to its Value. The
// decoder parses with number/value coercion off, so cells are normally
// strings (or, rarely, a jsonic-shaped structural that degrades to its
// display string); the numeric/boolean arms keep the conversion total
// should a decoder configuration ever re-enable coercion.
func delimitedCellValue(cell any) core.Value {
	switch v := cell.(type) {
	case string:
		return core.NewString(v)
	case float64:
		if v == float64(int64(v)) && !math.IsInf(v, 0) && !math.IsNaN(v) {
			return core.NewInteger(int64(v))
		}
		return core.NewFloat(v)
	case bool:
		return core.NewBoolean(v)
	default:
		return core.NewString(fmt.Sprintf("%v", v))
	}
}

// encodeDelimited converts a table value to CSV/TSV text. It is a thin
// adapter over the canonical walk-based tabular encoder (emit.go) — the single
// emit code path — keeping its name and signature for the existing callers and
// tests. Unlike the `emit csv` surface (which raises emit_unsupported for a
// non-tabular shape), the legacy write/read path degrades a non-table value to
// its display string, preserving prior behaviour.
func encodeDelimited(v core.Value, sep string) (string, error) {
	s, err := encodeTabular(v, sep, "csv")
	if err != nil && EmitErrorCode(err) == "emit_unsupported" {
		return v.String(), nil
	}
	return s, err
}

// DefaultExtensions returns the built-in file-extension→format-name map
// (lowercase keys, no leading dot). The mapping is many-to-one — several
// extensions may share one format (cfg/conf/ini→ini, yml/yaml→yaml) — and
// a host may override it (lang's SetHostExtensions and RegisterFormat). An
// extension absent from the map decodes as plain text.
func DefaultExtensions() map[string]string {
	return map[string]string{
		"csv":      "csv",
		"tsv":      "tsv",
		"json":     "json",
		"jsonic":   "jsonic",
		"txt":      "text",
		"ini":      "ini",
		"cfg":      "ini",
		"conf":     "ini",
		"cnf":      "ini",
		"yml":      "yaml",
		"yaml":     "yaml",
		"toml":     "toml",
		"xml":      "xml",
		"json5":    "json5",
		"jsonc":    "jsonc",
		"zon":      "zon",
		"md":       "markdown",
		"markdown": "markdown",
		"rss":      "feed",
		"atom":     "feed",
	}
}

// DefaultFormats returns the built-in format registry: read's own
// encodable decoders (text/json/jsonic/lines/csv/tsv) plus the read-only
// tabnas family folded in from TabnasKinds. The tabnas kinds whose names
// read already owns (json/jsonic/csv) are skipped, so read keeps its
// table-producing csv and its multisource-aware jsonic — only the formats
// read otherwise lacks (ini/json5/jsonc/toml/yaml/xml/zon/markdown/feed)
// are added.
func DefaultFormats() map[string]Format {
	m := map[string]Format{
		"text":   &TextFormat{},
		"json":   &JSONFormat{},
		"jsonic": &JsonicFormat{},
		"lines":  &LinesFormat{},
		"csv":    &CSVFormat{},
		"tsv":    &TSVFormat{},
	}
	for _, k := range TabnasKinds() {
		if _, taken := m[k.Name]; taken {
			continue
		}
		m[k.Name] = &TabnasFormat{Kind: k}
	}
	return m
}
