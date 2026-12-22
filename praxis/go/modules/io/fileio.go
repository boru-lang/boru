package io

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	format "github.com/boru-lang/boru/pure/format/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// Special path constants for stdio streams.
const (
	pathStdin  = "<stdin>"
	pathStdout = "<stdout>"
	pathStderr = "<stderr>"
)

// fileOpError codes a FileOps failure, preferring the code the failure
// ALREADY identifies itself by.
//
// A policy refusal is not a read failure: the remedy is to change the
// policy, not the path, and the code is the only part of an Error a
// `case` arm can dispatch on. policy.Denied has carried that code
// (`permission_denied`, `capability_not_installed`, …) all along, and
// `praxis/go/policy/error.go` says an engine adapter copies it onto the
// produced BoruError — this was the fileops half of that adapter, written
// first because REFERENCE.md's codes table is mostly about fileops. The
// general form now lives in praxis/go/policy_error.go and covers network,
// process, vault and terminal too; this function is the one site that wants
// a different DETAIL, so it keeps its own shape and shares the classifier.
//
// def is the word's own code (`read_error` / `write_error`), used when the
// failure is an ordinary I/O error with nothing more specific to say.
//
// The uninstalled-capability arm stays local rather than moving to the
// shared classifier because it is a different error TYPE: fileops signals
// an uninstalled capability with `*praxis.NotInstalledError`, not with a
// `*policy.Denied`, since the FileOps wrapper is swapped out wholesale
// rather than consulted and declined.
//
// The two answers are kept apart on purpose: a rule said no (widen the
// rule) versus the capability isn't there at all (install it).
func fileOpError(r *core.Registry, def, word, detail string, err error, pos core.SrcPos) error {
	// A mounted file system's handler is chosen as a call would choose it,
	// and a test of its signature refused past the bound goes up as it is,
	// not as the op's error (NUR535): it is no failure of the file's.
	if core.IsValueTooDeep(err) {
		return err
	}
	var missing *praxis.NotInstalledError
	if errors.As(err, &missing) {
		return r.BoruErrorAt("capability_not_installed", detail, word, pos)
	}
	// The shared adapter (praxis.PolicyRefusalCoded), so fileops and every
	// other gated capability answer a refusal with the same code. This site
	// passes its OWN detail: a file op has already built a "read: …" /
	// "write: …" message naming the path, which is more use to the reader
	// than the blame trail.
	//
	// A policy refusal keeps the adapter's UNPOSITIONED error: the adapter is
	// shared by every gated capability, and threading a position through it is
	// the rest of the positionless-error work (design note: the boru:io pilot
	// covers this word's OWN failures, not the policy layer's). The two arms
	// either side of it do carry the call's position.
	if coded, ok := praxis.PolicyRefusalCoded(r, word, detail, err); ok {
		return coded
	}
	return r.BoruErrorAt(def, detail, word, pos)
}

// tableStore is the host's table store, as a read sees it: what the host
// installed under praxis.CapSQLite (the language installs its SQLite
// store there), through the one method a read calls. A read that decodes
// a table stores it under the file's base name, so a query reaches it by
// that name.
type tableStore interface {
	StoreTable(name string, td core.TableData) error
}

// hostTableStore returns r's table store, or nil when the host installed
// none.
func hostTableStore(r *core.Registry) tableStore {
	s, _, _ := core.Cap[tableStore](r, praxis.CapSQLite)
	return s
}

// FormatFromExt returns the name of the format path's extension maps to
// in r's extension map (HostExtensions): "" when the extension is
// unmapped or no map is installed, where a read falls back to text.
func FormatFromExt(r *core.Registry, path string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	if ext == "" {
		return ""
	}
	if m := HostExtensions(r); m != nil {
		if f, ok := m[ext]; ok {
			return f
		}
	}
	return ""
}

// normalizeLineEndings replaces all \r\n and \r with \n.
func normalizeLineEndings(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

// denormalizeLineEndings converts \n to the specified ending.
func denormalizeLineEndings(s string, nl string) string {
	switch nl {
	case "crlf":
		return strings.ReplaceAll(s, "\n", "\r\n")
	default:
		return s
	}
}

// applyNL applies line ending normalization based on the nl option.
func applyNL(content string, nl string) string {
	switch nl {
	case "lf":
		return normalizeLineEndings(content)
	case "crlf":
		return denormalizeLineEndings(normalizeLineEndings(content), "crlf")
	case "raw":
		return content
	default:
		return normalizeLineEndings(content)
	}
}

// parseFileOpts extracts options from a boru map value. fmtExplicit is
// true if the user explicitly set the fmt option. The remaining
// (non-reserved) keys are the decoder's: fileParserOpts reads them.
func parseFileOpts(opts core.Value) (enc, format, mode, nl string, fmtExplicit bool) {
	enc = "utf8"
	format = "text"
	mode = "write"
	nl = "lf"

	if !opts.Parent().Equal(core.TMap) || !core.IsConcrete(&opts) {
		return
	}
	m, _ := core.AsMap(opts)

	if s, ok := core.MapFieldString(m, "enc"); ok {
		enc = s
	}
	if s, ok := core.MapFieldString(m, "fmt"); ok {
		format = s
		fmtExplicit = true
	}
	if s, ok := core.MapFieldString(m, "mode"); ok {
		mode = s
	}
	if s, ok := core.MapFieldString(m, "nl"); ok {
		nl = s
	}

	return
}

// fileParserOpts is every non-reserved key of read's options, forwarded to
// an opts-aware decoder — e.g. `read foo.csv {fmt:'csv'
// field:{separation:';'}}` yields {field:{separation:';'}}. It is nil when
// no extra keys exist. The decode's answer depends on them, so options
// nested past core.MaxValueDepth are refused (value_depth.go), not
// dropped.
func fileParserOpts(opts core.Value) (map[string]any, error) {
	if !opts.Parent().Equal(core.TMap) || !core.IsConcrete(&opts) {
		return nil, nil
	}
	conv, err := pure.ValueToAnyStrict(opts, "read")
	if err != nil {
		return nil, err
	}
	// A map-typed value with no entries of its own (a record or typed-map
	// type) converts to its print: no map, and no options. delete on the
	// nil map is a no-op.
	raw, _ := conv.(map[string]any)
	delete(raw, "enc")
	delete(raw, "fmt")
	delete(raw, "mode")
	delete(raw, "nl")
	delete(raw, "atomic")
	if len(raw) == 0 {
		return nil, nil
	}
	return raw, nil
}

// valueToJsonic converts a boru Value to a compact json/jsonic-compatible
// string for a file write. It is a thin wrapper over the canonical
// walk-based json encoder (format.EncodeJSON, in pure/format/go) — the
// single emit code path. Compact, double-quoted keys (the json profile),
// byte-for-byte identical to the previous hand-rolled implementation. A
// value nested past core.MaxValueDepth is refused, `evaluation_limit`, and
// nothing is written.
func valueToJsonic(v core.Value) (string, error) {
	return format.EncodeJSON(v, nil, "write")
}

// Read reads path through r's effective file access and decodes it with
// the format named name, as `IO.read` reads a path it was given that
// format for: UTF-8, line endings normalised, a table stored in the host's
// table store. The language's module loader reads a data file an import
// names, and a module's resources, with it.
func Read(r *core.Registry, path, name string) ([]core.Value, error) {
	return doRead(r, path, "utf8", name, "lf", nil, core.SrcPos{})
}

// doRead reads path — or the stream it names — with the encoding enc, the
// format named name ("" for text) and the line-ending mode nl, passing opts to
// a format that takes parser options; pos is the read's position, for a
// refusal.
func doRead(r *core.Registry, path, enc, name, nl string, opts map[string]any, pos core.SrcPos) ([]core.Value, error) {
	var data []byte
	var err error

	if path == pathStdout || path == pathStderr {
		return nil, r.BoruErrorAt("read_error", "read: cannot read from an output stream", "read", pos)
	}

	// read_error, not a bare fmt.Errorf. These were the only UNCODED
	// failures left in the word, and they are the two most ordinary ones —
	// a missing path and an unreadable stream — so `do [IO.read p] error
	// [dot code]` answered `None` for exactly the cases a handler wants to
	// branch on, while the word's own decode/format failures below were
	// already `read_error`.
	if path == pathStdin {
		// Through the SHARED buffered reader, not r.Input directly. IO.read-line
		// reads ahead by necessity, so a whole-stream read that went straight to
		// r.Input would skip whatever read-line had already buffered — silently.
		// One reader means `IO.read-line` then `IO.read` yields the rest of the
		// stream (lines.go). With no line read first the buffer is empty and
		// this is byte-for-byte the old io.ReadAll(r.Input).
		// Through the holder's LOCKED drain, not io.ReadAll over the reader
		// it hands back: the buffer is shared with IO.read-line and with
		// every concurrency fork, so a read outside the lock races the same
		// way the line read did.
		data, err = stdinReadAll(r)
		if err != nil {
			return nil, r.BoruErrorAt("read_error", fmt.Sprintf("read: stdin: %v", err), "read", pos)
		}
	} else {
		data, err = praxis.EffectiveFileOps(r).ReadFile(path)
		if err != nil {
			return nil, fileOpError(r, "read_error", "read", fmt.Sprintf("read: %v", err), err, pos)
		}
	}

	// Decode BEFORE newline normalization: a utf16 CRLF is `\r\x00\n\x00`
	// on the wire, so applyNL over the raw bytes would corrupt the stream.
	text, err := decodeEnc(data, enc)
	if err != nil {
		return nil, r.BoruError("read_error", fmt.Sprintf("read: %v", err), "read")
	}
	content := applyNL(text, nl)

	f, ok := HostFormats(r)[name]
	if !ok {
		return nil, r.BoruError("read_error", fmt.Sprintf("read: unknown format: %s", name), "read")
	}
	f = readingFormat(r, f) // a jsonic include is read as this document was

	var result []core.Value
	if d, ok := f.(format.DecodeOpter); ok && len(opts) > 0 {
		result, err = d.DecodeOpts(content, opts)
	} else {
		result, err = f.Decode(content)
	}
	if err != nil {
		if core.IsValueTooDeep(err) {
			// A document nested past the depth bound is refused, not
			// malformed (NUR535): the refusal goes up as it is.
			return nil, err
		}
		return nil, r.BoruErrorAt("read_error", fmt.Sprintf("read: %v", err), "read", pos)
	}

	// Store table data in SQLite for formats that produce tables.
	if store := hostTableStore(r); store != nil && len(result) == 1 {
		if td, ok := result[0].Data().(core.TableData); ok {
			// Derive table name from file path (basename without extension).
			baseName := path
			if idx := strings.LastIndex(baseName, "/"); idx >= 0 {
				baseName = baseName[idx+1:]
			}
			if idx := strings.LastIndex(baseName, "\\"); idx >= 0 {
				baseName = baseName[idx+1:]
			}
			if idx := strings.LastIndex(baseName, "."); idx >= 0 {
				baseName = baseName[:idx]
			}

			if err := store.StoreTable(baseName, td); err != nil {
				return nil, r.BoruErrorAt("read_error",
					fmt.Sprintf("read: sqlite store: %v", err), "read", pos)
			}
			td.SQLite = true
			td.TableName = baseName
			result[0] = core.NewValueRaw(core.TList, td)
		}
	}

	return result, nil
}

// validateWriteOptionCombo is doWrite's FIRST fallible step, and a pure
// function of the option flags alone: {exclusive} means "create, failing
// if the path exists", which cannot be reconciled with an append or with
// the write-temp-then-rename atomic path.
//
// Split out so the check-mode mirror can run it in the handler's ORDER.
// encodeEnc comes later, so a mirror that validated only the encoding
// reported the wrong error whenever both were wrong — and reported
// nothing at all when only this was.
func validateWriteOptionCombo(r *core.Registry, atomic, exclusive bool, mode string, pos core.SrcPos) error {
	if exclusive && (atomic || mode == "append") {
		return r.BoruErrorAt("write_error", "write: {exclusive} cannot combine with {atomic} or append mode", "write", pos)
	}
	return nil
}

func doWrite(r *core.Registry, path, content, enc, format, mode, nl string, atomic, exclusive bool, pos core.SrcPos) ([]core.Value, error) {
	content = applyNL(content, nl)

	if err := validateWriteOptionCombo(r, atomic, exclusive, mode, pos); err != nil {
		return nil, err
	}

	// Handle stdout/stderr special paths.
	if path == pathStdout || path == pathStderr {
		var w io.Writer
		if path == pathStdout {
			w = r.Output
		} else {
			w = r.ErrOutput
		}
		if _, err := fmt.Fprint(w, content); err != nil {
			return nil, r.BoruErrorAt("write_error", fmt.Sprintf("write: %v", err), "write", pos)
		}
		return []core.Value{core.NewString(path)}, nil
	}

	// Append merges at the TEXT level — decode the existing bytes, then
	// re-encode the concatenation once. For utf8 the decode is a
	// pass-through so this is the historical byte-append; for utf16 a
	// byte-append would splice a second BOM into the middle of the file.
	if mode == "append" {
		if existing, rerr := praxis.EffectiveFileOps(r).ReadFile(path); rerr == nil {
			prev, derr := decodeEnc(existing, enc)
			if derr != nil {
				return nil, r.BoruErrorAt("write_error", fmt.Sprintf("write: append: %v", derr), "write", pos)
			}
			content = prev + content
		}
	}

	data, encErr := encodeEnc(content, enc)
	if encErr != nil {
		return nil, r.BoruErrorAt("write_error", fmt.Sprintf("write: %v", encErr), "write", pos)
	}

	// {exclusive} opens with O_EXCL: a refusal (the path already exists)
	// mutates nothing, and is a write_error.
	if exclusive {
		if err := writeExclusive(r, path, data); err != nil {
			// A coded BoruError (not a bare fmt.Errorf): the failure has a
			// code to dispatch on.
			return nil, fileOpError(r, "write_error", "write", fmt.Sprintf("write: %v", err), err, pos)
		}
		return []core.Value{core.NewString(path)}, nil
	}
	// write_error for the same reason the {exclusive} branch above gives:
	// a coded BoruError gives the failure a code to dispatch on.
	if atomic {
		if err := writeAtomic(r, path, data); err != nil {
			return nil, fileOpError(r, "write_error", "write", fmt.Sprintf("write: %v", err), err, pos)
		}
		return []core.Value{core.NewString(path)}, nil
	}
	if err := praxis.EffectiveFileOps(r).WriteFile(path, data, 0644); err != nil {
		return nil, fileOpError(r, "write_error", "write", fmt.Sprintf("write: %v", err), err, pos)
	}

	return []core.Value{core.NewString(path)}, nil
}

// writeExclusive is the {exclusive:true} write path: it creates path with
// O_EXCL — a true atomic create that fails if the path already exists,
// with no check-then-write TOCTOU — writes the data, and closes.
func writeExclusive(r *core.Registry, path string, data []byte) error {
	h, err := praxis.EffectiveFileOps(r).Open(path, capabilities.OpenOpts{Write: true, Create: true, Exclusive: true})
	if err != nil {
		return err // EEXIST (or a gate refusal): nothing was created
	}
	_, werr := h.Write(data)
	cerr := h.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// writeAtomic is the {atomic:true} write path: the bytes land in a temp
// file IN THE TARGET'S DIRECTORY (rename atomicity holds only within one
// filesystem — the global tmp root may be a different mount), then a
// rename replaces the target in one step. A failure removes the temp
// (best-effort) rather than stranding it — in particular a backend
// without rename (a minimal mount) declines CLEANLY.
func writeAtomic(r *core.Registry, path string, data []byte) error {
	ops := praxis.EffectiveFileOps(r)
	dir := filepath.Dir(path)
	tmp, err := ops.TempFile(dir, ".boru-atomic-*")
	if err != nil {
		return fmt.Errorf("atomic: %w", err)
	}
	if err := ops.WriteFile(tmp, data, 0o644); err != nil {
		_ = ops.Remove(tmp, false)
		return fmt.Errorf("atomic: %w", err)
	}
	if err := ops.Rename(tmp, path); err != nil {
		_ = ops.Remove(tmp, false)
		return fmt.Errorf("atomic: %w", err)
	}
	return nil
}
