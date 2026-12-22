package io

import (
	"fmt"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	format "github.com/boru-lang/boru/pure/format/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// ---- file I/O handlers ----

// extractPath returns the routing path from a Stream handle or a Pathon. A
// Stream atom (stdin/stdout/stderr) resolves to its internal stream sentinel
// so doRead/doWrite route to the host stream; a Pathon renders to its path
// string. File I/O is Pathon-only — string paths are not accepted — so these
// are the only two shapes reaching here.
func extractPath(v core.Value) string {
	if sentinel, ok := streamSentinel(v); ok {
		return sentinel
	}
	_as5, _ := core.AsPathon(v)
	return _as5.String()
}

// returnPath is the value a filesystem word hands back: the Pathon or Stream
// handle the caller passed. Every io target is now a value-carrying micron or
// stream handle, so the input is returned verbatim — the resolved path string
// is used only for the operation itself, never as the return.
func returnPath(v core.Value) core.Value {
	return v
}

func readHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	path := extractPath(args[0])
	format := FormatFromExt(r, path)
	if format == "" {
		format = "text"
	}
	return doRead(r, path, "utf8", format, "lf", nil, args[0].Pos())
}

// readReturns is the check-mode result model for read's Pathon sigs.
// The FORMAT decision — String vs Bytes vs the structured decoders — is
// the handler's own routing over statically-known data (the target's
// extension, the enc/offset/length opts), so with a CONCRETE Pathon
// (and concrete opts, on the opts sig) the model resolves the same
// routing and the residual carries the format's decode type; only the
// TYPE is decided, the content stays a carrier. Anything
// value-dependent — a carrier target (a Stream or handle can never be
// concrete at check time, so those sigs need no model), a computed
// opts map, a format whose decode shape depends on the payload —
// declines to the declared dynamic Any, byte-identical to the bare
// `Returns: [Any]` residual.
func readReturns(withOpts bool) core.ReturnsFunc {
	dynAny := func() []core.Value {
		c := core.NewCarrier(core.TAny)
		core.SetDynamic(&c, true)
		return []core.Value{c}
	}
	return func(args []core.Value, r *core.Registry) []core.Value {
		if r == nil || len(args) < 1 || !core.IsConcrete(&args[0]) {
			return dynAny()
		}
		pi, err := core.AsPathon(args[0])
		if err != nil {
			return dynAny()
		}
		path := pi.String()
		if withOpts {
			// DEEP-concrete, not merely concrete: this model ROUTES on the
			// options' interior (enc picks Bytes vs String, offset/length
			// pick the positioned read, fmt overrides the extension), and a
			// carrier FIELD inside a concrete map reads as absent — so a
			// computed `{enc: e}` would silently take the utf8 default and
			// claim String where the run produces Bytes. That was a real
			// soundness violation, caught before merge.
			if len(args) < 2 || !core.DeepConcrete(args[1]) {
				return dynAny()
			}
			// Mirror readOptsHandler: the binary / positioned bypass
			// first ({enc:'bytes'} reads Bytes, {offset}/{length} slices
			// the decoded text), then the explicit-format / extension
			// resolution doRead routes on.
			enc, format, _, _, fmtExplicit := parseFileOpts(args[1])
			if enc == "bytes" || enc == "binary" {
				return []core.Value{core.NewCarrier(pure.TBytes)}
			}
			_, hasOffset := mapIntOpt(args[1], "offset")
			_, hasLength := mapIntOpt(args[1], "length")
			if hasOffset || hasLength {
				return []core.Value{core.NewCarrier(core.TString)}
			}
			if !fmtExplicit {
				if extFmt := FormatFromExt(r, path); extFmt != "" {
					format = extFmt
				}
			}
			return readFormatResult(format, dynAny)
		}
		format := FormatFromExt(r, path)
		if format == "" {
			format = "text"
		}
		return readFormatResult(format, dynAny)
	}
}

// writeEncMirror flags a write whose ENCODING provably fails at run
// time: an unknown {enc:} name, or content carrying a character the
// requested encoding cannot represent (`"€" {enc:'latin1'}`). Both come
// from encodeEnc — doWrite's own encoder, a pure function of
// (content, enc) — so the mirror runs exactly that and wraps it the way
// doWrite does, keeping code and detail byte-identical.
//
// Gated on deep concreteness of the OPTIONS map (a computed {enc:} must
// not be read as a missing one) and on a concrete String content. A
// Bytes payload is written verbatim with no encoding step, so those
// sigs carry no mirror at all.
func writeEncMirror(optsAt int) core.ReturnsFunc {
	base := writeReturns()
	gate := check.DeepConcreteOptionsAt(optsAt)
	return check.MirrorReturns("write",
		func(args []core.Value) bool {
			if !gate(args) || len(args) <= optsAt || !core.IsConcrete(&args[1]) {
				return false
			}
			// A RESERVED STREAM path never reaches the encoder: doWrite
			// branches on the sentinel and prints the content verbatim
			// (fileio.go, the pathStdout / pathStderr arm), returning
			// before encodeEnc. So `IO.write (make Pathon "<stdout>") "€"
			// {enc:'latin1'}` runs fine, and a mirror that encoded anyway
			// rejected a working program — a false positive caught in
			// review before merge. Reuse the handler's own predicate so
			// the two cannot drift.
			return !isStreamPath(extractPath(args[0]))
		},
		func(args []core.Value, r *core.Registry) error {
			// writeOptsHandler's order, top to bottom. The anchor is the
			// HANDLER, not doWrite: writeOptsHandler rejects a read-only
			// {fmt:} before it ever calls doWrite, so `{fmt:"xml"
			// exclusive:true atomic:true}` raises the FORMAT error at run
			// time. Modelling doWrite's first step and calling that the
			// beginning named the option combo instead — the same mistake
			// this file's audit was fixing, one frame up.
			enc, format, mode, _, fmtExplicit := parseFileOpts(args[optsAt])
			if fErr := checkWritableFormat(r, format, fmtExplicit); fErr != nil {
				return fErr
			}
			if cErr := validateWriteOptionCombo(r,
				mapBoolOpt(args[optsAt], "atomic", false),
				mapBoolOpt(args[optsAt], "exclusive", false),
				mode, args[0].Pos()); cErr != nil {
				return cErr
			}
			// A TString slot can hold a DepScalar CONSTRAINT (`String len
			// 5`), which AsConcreteString rejects rather than reading as a
			// zero value — there is no literal text to encode, so the
			// mirror declines and the runtime owns it.
			content, err := args[1].AsConcreteString()
			if err != nil {
				return nil
			}
			if _, encErr := encodeEnc(content, enc); encErr != nil {
				return r.BoruError("write_error", fmt.Sprintf("write: %v", encErr), "write")
			}
			return nil
		}, base)
}

// writeReturns is the check-mode result model for write's Pathon sigs:
// the runtime hands back the target it wrote to VERBATIM (returnPath),
// so a concrete Pathon argument IS the result — returning it keeps the
// construction concrete through a write-then-read chain
// (`IO.read (IO.write p "x")`), where the declared [Pathon] return
// minted a fresh carrier and stranded read's format routing. Identity
// is faithful by the same token: the runtime returns the caller's
// value, not a fresh mint, so the model returning args[0] aliases
// exactly where the interpreter does. A non-concrete target keeps the
// declared fresh carrier.
func writeReturns() core.ReturnsFunc {
	return func(args []core.Value, r *core.Registry) []core.Value {
		if len(args) >= 1 && core.IsConcrete(&args[0]) {
			if _, err := core.AsPathon(args[0]); err == nil {
				return []core.Value{args[0]}
			}
		}
		return []core.Value{core.NewCarrier(core.TPathon)}
	}
}

// readFormatResult maps a resolved format name to its decode's result
// type: text yields one String; lines a List of line strings; csv/tsv
// a table-shaped List (TableData rides Parent=TList through both the
// plain and the sqlite-stored wrapping). Every other format's shape
// depends on the payload (a json root may be any node), so those
// decline to the dynamic Any the sig declares.
func readFormatResult(format string, dynAny func() []core.Value) []core.Value {
	switch format {
	case "text":
		return []core.Value{core.NewCarrier(core.TString)}
	case "lines":
		return []core.Value{core.NewCarrier(core.TList)}
	case "csv", "tsv":
		return []core.Value{core.NewCarrier(core.TList)}
	}
	return dynAny()
}

func readOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	path := extractPath(args[0])
	enc, format, _, nl, fmtExplicit := parseFileOpts(args[1])
	parserOpts, err := fileParserOpts(args[1])
	if err != nil {
		return nil, err
	}
	// Binary ({enc:'bytes'}) and positioned ({offset}/{length}) reads bypass
	// format decoding; anything else falls through to the normal decode path.
	if res, handled, err := tryBinaryRead(r, path, enc, args[1]); handled {
		if err != nil {
			return nil, r.BoruError("read_error", fmt.Sprintf("read: %v", err), "read")
		}
		return res, nil
	}
	if !fmtExplicit {
		if extFmt := FormatFromExt(r, path); extFmt != "" {
			format = extFmt
		}
	}
	return doRead(r, path, enc, format, nl, parserOpts, args[0].Pos())
}

// Reversed handler for stack-first usage: "path" {opts} read
// In nearest-first stack matching, opts (top) maps to sig[0], path to sig[1].
func readOptsRevHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	return readOptsHandler([]core.Value{args[1], args[0]}, ctx, stack, r)
}

func writeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	path := extractPath(args[0])
	content, _ := args[1].AsConcreteString()
	result, err := doWrite(r, path, content, "utf8", "text", "write", "lf", false, false, args[0].Pos())
	if err != nil {
		return result, err
	}
	return []core.Value{returnPath(args[0])}, nil
}

func writeOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	path := extractPath(args[0])
	content, _ := args[1].AsConcreteString()
	enc, format, mode, nl, fmtExplicit := parseFileOpts(args[2])
	if err := checkWritableFormat(r, format, fmtExplicit); err != nil {
		return nil, err
	}
	result, err := doWrite(r, path, content, enc, format, mode, nl, mapBoolOpt(args[2], "atomic", false), mapBoolOpt(args[2], "exclusive", false), args[0].Pos())
	if err != nil {
		return result, err
	}
	return []core.Value{returnPath(args[0])}, nil
}

// checkWritableFormat rejects a write whose explicit {fmt:…} resolves to a
// read-only (parser-backed) format. Write is otherwise extension-blind —
// only an explicit fmt triggers the check — so every existing write call
// (no fmt, or an encodable fmt) is unaffected.
func checkWritableFormat(r *core.Registry, name string, fmtExplicit bool) error {
	if !fmtExplicit {
		return nil
	}
	f, ok := HostFormats(r)[name]
	if !ok {
		return nil // unknown format is doWrite's concern; nothing read-only to reject
	}
	if ro, ok := f.(format.ReadOnlyFormat); ok && ro.ReadOnly() {
		return r.BoruErrorHint("write_error",
			fmt.Sprintf("write: format %q is read-only", name), "write",
			"write supports text/json/jsonic/lines/csv/tsv")
	}
	return nil
}

// writeAnyHandler: [path/string/stream, any] -> [path/string/stream].
// Serializes non-string data with no options map required — the value is
// encoded as jsonic (the same default the options form upgrades to).
func writeAnyHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	path := extractPath(args[0])
	content, err := valueToJsonic(args[1])
	if err != nil {
		return nil, err
	}
	result, err := doWrite(r, path, content, "utf8", "jsonic", "write", "lf", false, false, args[0].Pos())
	if err != nil {
		return result, err
	}
	return []core.Value{returnPath(args[0])}, nil
}

// write: [path/string, any, map] -> [path/string] (for non-string data with fmt)
func writeAnyOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	path := extractPath(args[0])
	_, format, mode, nl, fmtExplicit := parseFileOpts(args[2])
	if err := checkWritableFormat(r, format, fmtExplicit); err != nil {
		return nil, err
	}
	if format == "text" {
		format = "jsonic"
	}
	content, err := valueToJsonic(args[1])
	if err != nil {
		return nil, err
	}
	result, err := doWrite(r, path, content, "utf8", format, mode, nl, mapBoolOpt(args[2], "atomic", false), mapBoolOpt(args[2], "exclusive", false), args[0].Pos())
	if err != nil {
		return result, err
	}
	return []core.Value{returnPath(args[0])}, nil
}
