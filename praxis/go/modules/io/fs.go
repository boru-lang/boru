package io

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// fs.go holds the boru:io filesystem-structure words — stat, list, remove,
// move, and copy — plus the shared record/option helpers. Handlers route
// every filesystem touch through EffectiveFileOps(r) (so the in-memory
// backing engages under context.__sys.fs) and reuse extractPath for target
// routing.

// mapBoolOpt reads one boolean key from an options map, returning def when the
// value is not a concrete map or the key is absent. It is the single option
// reader all of the io words share.
func mapBoolOpt(opts core.Value, key string, def bool) bool {
	if !opts.Parent().Equal(core.TMap) || !core.IsConcrete(&opts) {
		return def
	}
	m, _ := core.AsMap(opts)
	if m == nil {
		return def
	}
	if v, ok := core.MapFieldBoolean(m, key); ok {
		return v
	}
	return def
}

// mtimeUnix renders a modification time as Unix seconds, mapping the zero
// time (an unset in-memory mtime) to 0 rather than a large negative number.
func mtimeUnix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// buildStatRecord turns a host FileInfo into the boru stat record: a Map with
// name/path/type/size/mode/mtime (and target for a symlink). `type` is a
// FileType atom so `(stat p).type is IO.FileType` holds.
func buildStatRecord(fi capabilities.FileInfo, path string, fileType *core.Type) core.Value {
	om := core.NewOrderedMap()
	om.Set("name", core.NewString(fi.Name))
	om.Set("path", core.NewString(path))
	om.Set("type", newFileTypeAtom(fileTypeName(fi), fileType))
	om.Set("size", core.NewInteger(fi.Size))
	om.Set("mode", core.NewInteger(int64(fi.Mode.Perm())))
	om.Set("mtime", core.NewInteger(mtimeUnix(fi.ModTime)))
	// owner / group are the uid/gid, or -1 where the backend cannot know
	// them (Windows, a mounted filesystem without owner fields).
	om.Set("owner", core.NewInteger(int64(fi.UID)))
	om.Set("group", core.NewInteger(int64(fi.GID)))
	if fi.Symlink {
		om.Set("target", core.NewString(fi.Target))
	}
	return core.NewMap(om)
}

// statShapeReturns is stat's check-mode result model: the same dynamic
// Map∪None union ReturnsDynUnion declared before it, with the Map
// alternative SHAPED — a record schema of buildStatRecord's fixed field
// set — so a field read through the union resolves its declared type
// (getNodeReturns' dynamic-disjunct schema branch) instead of widening
// at dynamic(Any). Conditional fields are declared too (target rides
// symlinks, xattr rides {xattr:true}): a schema read is GRADUAL
// (recordSchemaFieldReturns), so a field absent at run time reads
// optimistically and is discharged by a guard, never claimed strictly.
// Everything is built INSIDE the closure — fresh value identities per
// invocation (the def-slot aliasing lesson from #343's read-line
// incident).
func statShapeReturns(fileType *core.Type) core.ReturnsFunc {
	return func(_ []core.Value, _ *core.Registry) []core.Value {
		f := core.NewOrderedMap()
		f.Set("name", core.NewTypeLiteral(core.TString))
		f.Set("path", core.NewTypeLiteral(core.TString))
		f.Set("type", core.NewTypeLiteral(fileType))
		f.Set("size", core.NewTypeLiteral(core.TInteger))
		f.Set("mode", core.NewTypeLiteral(core.TInteger))
		f.Set("mtime", core.NewTypeLiteral(core.TInteger))
		f.Set("owner", core.NewTypeLiteral(core.TInteger))
		f.Set("group", core.NewTypeLiteral(core.TInteger))
		f.Set("target", core.NewTypeLiteral(core.TString))
		f.Set("xattr", core.NewTypeLiteral(core.TMap))
		return []core.Value{core.NewDynamicCarrierValue(core.NewDisjunct([]core.Value{
			core.NewRecordType(f), core.NewTypeLiteral(core.TNone),
		}))}
	}
}

// spaceShapeReturns is space's check-mode result model — the record
// schema of spaceHandler's filesystem-stats map, dynamic like every
// schema claim over a runtime-populated container. Built inside the
// closure for the same identity discipline as statShapeReturns.
func spaceShapeReturns() core.ReturnsFunc {
	return func(_ []core.Value, _ *core.Registry) []core.Value {
		f := core.NewOrderedMap()
		f.Set("total", core.NewTypeLiteral(core.TInteger))
		f.Set("free", core.NewTypeLiteral(core.TInteger))
		f.Set("available", core.NewTypeLiteral(core.TInteger))
		f.Set("bsize", core.NewTypeLiteral(core.TInteger))
		f.Set("type", core.NewTypeLiteral(core.TString))
		return []core.Value{core.NewDynamicCarrierValue(core.NewRecordType(f))}
	}
}

// xattrValue renders one attribute payload: a String when the bytes are
// valid UTF-8, Bytes otherwise — the mount read-payload convention.
func xattrValue(v []byte) core.Value {
	if utf8.Valid(v) {
		return core.NewString(string(v))
	}
	return pure.NewBytes(v)
}

// boruToHostXattr / hostToBoruXattr map plain boru attribute names onto the
// host's namespace: Linux user xattrs live in the mandatory `user.`
// namespace, Darwin uses flat names (capabilities.XattrNamespacePrefix).
// The word layer owns this mapping, so boru programs spell `note` on every
// platform. hostToBoruXattr additionally reports whether the host name IS
// ours — attributes outside the namespace (security.selinux and friends)
// are not displayable or settable through the io words and are skipped.
func boruToHostXattr(name string) string {
	return capabilities.XattrNamespacePrefix + name
}

func hostToBoruXattr(host string) (string, bool) {
	return stripXattrNS(capabilities.XattrNamespacePrefix, host)
}

// stripXattrNS is hostToBoruXattr's platform-independent core, split out
// so BOTH prefix regimes (Linux's "user." and the flat "" of Darwin and
// the fallback platforms) are testable on any build.
func stripXattrNS(prefix, host string) (string, bool) {
	if prefix == "" {
		return host, true
	}
	if rest, ok := strings.CutPrefix(host, prefix); ok {
		return rest, true
	}
	return "", false
}

// attachXattrs adds the {xattr:{…}} sub-map to a stat record. A backend
// that does not support xattrs (the non-unix OS arm, an unextended
// mount) surfaces its compile failure as the stat error rather than a silent
// empty map — absence of support and absence of attributes must not
// look alike.
func attachXattrs(r *core.Registry, om core.Value, path string) error {
	return attachXattrsWithPrefix(r, om, path, capabilities.XattrNamespacePrefix)
}

func attachXattrsWithPrefix(r *core.Registry, om core.Value, path, prefix string) error {
	names, err := praxis.EffectiveFileOps(r).XattrList(path)
	if err != nil {
		return err
	}
	xs := core.NewOrderedMap()
	for _, host := range names {
		name, ours := stripXattrNS(prefix, host)
		if !ours {
			continue
		}
		v, gerr := praxis.EffectiveFileOps(r).XattrGet(path, host)
		if gerr != nil {
			return gerr
		}
		xs.Set(name, xattrValue(v))
	}
	// om is always the freshly built concrete map from buildStatRecord, so
	// AsMutableMap cannot fail — the blank error is the provably-dead-guard
	// idiom (design/TEST-SEAMS.10.md).
	m, _ := core.AsMutableMap(om)
	m.Set("xattr", core.NewMap(xs))
	return nil
}

// statHandler implements IO.stat. It returns a stat record, or `none` when
// the path does not exist (folding in exists/access); other errors (e.g. a
// symlink cycle, a policy denial) surface loudly. follow defaults true
// (dereference a symlink; {follow:false} for lstat); {resolve:true} sets
// .path to the absolute resolved form.
func statHandler(args []core.Value, r *core.Registry, fileType *core.Type, hasOpts bool) ([]core.Value, error) {
	follow, resolve, xattr := true, false, false
	if hasOpts {
		follow = mapBoolOpt(args[1], "follow", true)
		resolve = mapBoolOpt(args[1], "resolve", false)
		xattr = mapBoolOpt(args[1], "xattr", false)
	}
	path := extractPath(args[0])
	fi, err := praxis.EffectiveFileOps(r).Stat(path, follow)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
		}
		return nil, r.BoruError("stat_error", fmt.Sprintf("stat: %v", err), "stat")
	}
	displayPath := path
	if resolve {
		if rp, rerr := praxis.EffectiveFileOps(r).ResolvePath(path); rerr == nil {
			displayPath = rp
		}
	}
	rec := buildStatRecord(fi, displayPath, fileType)
	if xattr {
		if xerr := attachXattrs(r, rec, path); xerr != nil {
			return nil, r.BoruError("stat_error", fmt.Sprintf("stat: %v", xerr), "stat")
		}
	}
	return []core.Value{rec}, nil
}

// listEntry pairs a directory entry's metadata with its path relative to the
// listed root (the bare name for a shallow listing, a slash-joined path for a
// recursive walk).
type listEntry struct {
	info    capabilities.FileInfo
	relPath string
}

// maxTreeDepth is how deep the recursive directory walks (a recursive
// list, a recursive copy) go: each holds a Go frame for every level of the
// tree. On disk the system's limit on a path's length stops them first
// (PATH_MAX), but a file system a host provides need not have one — the
// in-memory MemFileOps, the playground's, has none, and a copy of a
// directory into itself there goes down without end. The bound is the one
// a value's walks stop at (core.MaxValueDepth).
const maxTreeDepth = core.MaxValueDepth

// errTreeTooDeep is the refusal of a directory tree nested past
// maxTreeDepth, for the word's own error to carry.
func errTreeTooDeep(path string) error {
	return fmt.Errorf("%s: the directory tree nests deeper than %d levels", path, maxTreeDepth)
}

// collectEntries lists root's children (recursing into subdirectories when
// recursive is set), prefixing relative paths with prefix. depth is root's
// level below the listed directory: past maxTreeDepth, the listing is
// refused.
func collectEntries(r *core.Registry, root, prefix string, recursive bool, depth int) ([]listEntry, error) {
	if depth > maxTreeDepth {
		return nil, errTreeTooDeep(root)
	}
	infos, err := praxis.EffectiveFileOps(r).ReadDir(root)
	if err != nil {
		return nil, err
	}
	out := make([]listEntry, 0, len(infos))
	for _, fi := range infos {
		rel := fi.Name
		if prefix != "" {
			rel = prefix + "/" + fi.Name
		}
		out = append(out, listEntry{info: fi, relPath: rel})
		if recursive && fi.IsDir {
			child, cerr := collectEntries(r, root+"/"+fi.Name, rel, recursive, depth+1)
			if cerr != nil {
				return nil, cerr
			}
			out = append(out, child...)
		}
	}
	return out, nil
}

// listHandler implements IO.list (readdir/walk). It returns a List of name
// strings, or of stat records with {detail:true}; {recursive:true} walks the
// whole subtree; {match:"*.txt"} keeps only entries whose relPath matches the
// glob (policy.Glob vocabulary: `*`/`?` stop at `/`, `**` spans components —
// so a recursive walk filters with `**/x.txt` shapes; character classes are
// NOT special, `[ab]` matches only the literal text `[ab]`).
func listHandler(args []core.Value, r *core.Registry, fileType *core.Type, hasOpts bool) ([]core.Value, error) {
	detail, recursive := false, false
	match, hasMatch := "", false
	if hasOpts {
		detail = mapBoolOpt(args[1], "detail", false)
		recursive = mapBoolOpt(args[1], "recursive", false)
		match, hasMatch = mapStrOpt(args[1], "match")
	}
	path := extractPath(args[0])
	entries, err := collectEntries(r, path, "", recursive, 0)
	if err != nil {
		return nil, r.BoruError("list_error", fmt.Sprintf("list: %v", err), "list")
	}
	items := make([]core.Value, 0, len(entries))
	for _, e := range entries {
		if hasMatch && !policy.Glob(match, e.relPath) {
			continue
		}
		if detail {
			items = append(items, buildStatRecord(e.info, e.relPath, fileType))
		} else {
			items = append(items, core.NewString(e.relPath))
		}
	}
	return []core.Value{core.NewList(items)}, nil
}

// doRemoveWord implements IO.remove: {recursive:true} removes a directory
// tree, {force:true} ignores an absent path. Returns the target it removed.
func doRemoveWord(args []core.Value, r *core.Registry, hasOpts bool) ([]core.Value, error) {
	recursive, force := false, false
	if hasOpts {
		recursive = mapBoolOpt(args[1], "recursive", false)
		force = mapBoolOpt(args[1], "force", false)
	}
	path := extractPath(args[0])
	err := praxis.EffectiveFileOps(r).Remove(path, recursive)
	if err != nil {
		if force && errors.Is(err, os.ErrNotExist) {
			return []core.Value{returnPath(args[0])}, nil
		}
		return nil, r.BoruError("remove_error", fmt.Sprintf("remove: %v", err), "remove")
	}
	return []core.Value{returnPath(args[0])}, nil
}

func ioRemoveHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doRemoveWord(args, r, false)
}

func ioRemoveOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doRemoveWord(args, r, true)
}

// refuseOverwrite is the shared {overwrite:false} guard for copy and move:
// when the option is present-and-false and the destination exists, decline
// with an exists-class error. This is a handler-layer check (rename(2) has
// no portable no-replace flag), so it is best-effort against a concurrent
// creator — the TOCTOU window is documented, matching Java's
// StandardCopyOption posture rather than an atomicity promise.
func refuseOverwrite(r *core.Registry, opts core.Value, dst, word string) error {
	if mapBoolOpt(opts, "overwrite", true) {
		return nil
	}
	if _, err := praxis.EffectiveFileOps(r).Stat(dst, false); err == nil {
		return r.BoruError(word+"_error",
			fmt.Sprintf("%s: destination %q already exists (overwrite is false)", word, dst), word)
	}
	return nil
}

// doMoveWord implements IO.move (rename/move); {overwrite:false} declines an
// existing destination. Returns the destination.
func doMoveWord(args []core.Value, r *core.Registry, hasOpts bool) ([]core.Value, error) {
	src := extractPath(args[0])
	dst := extractPath(args[1])
	if hasOpts {
		if err := refuseOverwrite(r, args[2], dst, "move"); err != nil {
			return nil, err
		}
	}
	if err := praxis.EffectiveFileOps(r).Rename(src, dst); err != nil {
		return nil, r.BoruError("move_error", fmt.Sprintf("move: %v", err), "move")
	}
	return []core.Value{returnPath(args[1])}, nil
}

func moveHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doMoveWord(args, r, false)
}

func moveOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doMoveWord(args, r, true)
}

// doCopy copies src to dst: a symlink is recreated, a directory is copied
// recursively (requires recursive), a file's bytes are read and written.
// depth is src's level below the copied directory (maxTreeDepth).
func doCopy(r *core.Registry, src, dst string, recursive bool, depth int) error {
	ops := praxis.EffectiveFileOps(r)
	fi, err := ops.Stat(src, false)
	if err != nil {
		return err
	}
	switch {
	case fi.Symlink:
		// Overwrite parity with the file case (WriteFile truncates an existing
		// file): the {overwrite:false} guard already ran in doCopyWord, so an
		// existing destination is replaced rather than triggering EEXIST from
		// Symlink. Removing an existing non-empty directory still declines, the
		// same as writing a file over a directory.
		if _, sErr := ops.Stat(dst, false); sErr == nil {
			if rmErr := ops.Remove(dst, false); rmErr != nil {
				return rmErr
			}
		}
		return ops.Symlink(fi.Target, dst)
	case fi.IsDir:
		if !recursive {
			return fmt.Errorf("%q is a directory (use {recursive:true})", src)
		}
		return copyTree(r, src, dst, depth)
	default:
		data, rerr := ops.ReadFile(src)
		if rerr != nil {
			return rerr
		}
		return ops.WriteFile(dst, data, fi.Mode.Perm())
	}
}

// copyTree recursively copies a directory, delegating each child to doCopy.
// A directory past maxTreeDepth is refused before anything is made for it:
// a copy into the directory it copies has no end.
func copyTree(r *core.Registry, src, dst string, depth int) error {
	if depth > maxTreeDepth {
		return errTreeTooDeep(src)
	}
	ops := praxis.EffectiveFileOps(r)
	if err := ops.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := ops.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := doCopy(r, src+"/"+e.Name, dst+"/"+e.Name, true, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// doCopyWord implements IO.copy. {recursive:true} copies a directory tree;
// {overwrite:false} declines an existing destination. Returns the destination.
func doCopyWord(args []core.Value, r *core.Registry, hasOpts bool) ([]core.Value, error) {
	src := extractPath(args[0])
	dst := extractPath(args[1])
	recursive := false
	if hasOpts {
		recursive = mapBoolOpt(args[2], "recursive", false)
		if err := refuseOverwrite(r, args[2], dst, "copy"); err != nil {
			return nil, err
		}
	}
	if err := doCopy(r, src, dst, recursive, 0); err != nil {
		return nil, r.BoruError("copy_error", fmt.Sprintf("copy: %v", err), "copy")
	}
	return []core.Value{returnPath(args[1])}, nil
}

func copyHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doCopyWord(args, r, false)
}

func copyOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doCopyWord(args, r, true)
}

// mapIntOpt reads one integer key from an options map, reporting presence.
func mapIntOpt(opts core.Value, key string) (int64, bool) {
	if !opts.Parent().Equal(core.TMap) || !core.IsConcrete(&opts) {
		return 0, false
	}
	m, _ := core.AsMap(opts)
	if m == nil {
		return 0, false
	}
	return core.MapFieldInteger(m, key)
}

// doLinkWord implements IO.link: a symbolic link (default) or a hard link
// ({hard:true}) at dst referring to src. Returns dst.
func doLinkWord(args []core.Value, r *core.Registry, hasOpts bool) ([]core.Value, error) {
	target := extractPath(args[0])
	link := extractPath(args[1])
	hard := false
	if hasOpts {
		hard = mapBoolOpt(args[2], "hard", false)
	}
	var err error
	if hard {
		err = praxis.EffectiveFileOps(r).Link(target, link)
	} else {
		err = praxis.EffectiveFileOps(r).Symlink(target, link)
	}
	if err != nil {
		return nil, r.BoruError("link_error", fmt.Sprintf("link: %v", err), "link")
	}
	return []core.Value{returnPath(args[1])}, nil
}

func linkHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doLinkWord(args, r, false)
}

func linkOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doLinkWord(args, r, true)
}

// applyTouch is IO.touch's core: create the file if absent (Unix touch), then
// apply the metadata options {mode, mtime, atime, size}. It is a standalone
// function so its error branches are directly reachable in tests.
func applyTouch(ops capabilities.FileOps, path string, opts core.Value, hasOpts bool) error {
	if _, err := ops.Stat(path, false); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if werr := ops.WriteFile(path, []byte{}, 0o644); werr != nil {
			return werr
		}
	}
	if !hasOpts {
		return nil
	}
	if mode, ok := mapIntOpt(opts, "mode"); ok {
		if err := ops.Chmod(path, os.FileMode(mode)); err != nil {
			return err
		}
	}
	// {size} is applied BEFORE {mtime}/{atime}: truncate(2) itself updates
	// the file's mtime (on the real filesystem and, faithfully, in mem), so
	// an explicit {mtime} must land after the resize to win.
	if size, ok := mapIntOpt(opts, "size"); ok {
		if err := ops.Truncate(path, size); err != nil {
			return err
		}
	}
	mtime, hasM := mapIntOpt(opts, "mtime")
	atime, hasA := mapIntOpt(opts, "atime")
	if hasM || hasA {
		mt, at := time.Unix(mtime, 0), time.Unix(atime, 0)
		if !hasM {
			mt = at
		}
		if !hasA {
			at = mt
		}
		if err := ops.Chtimes(path, at, mt); err != nil {
			return err
		}
	}
	// {owner} / {group} re-own the entry (an omitted id stays unchanged —
	// the chown -1 convention); {xattr:{k:v}} sets extended attributes.
	owner, hasO := mapIntOpt(opts, "owner")
	group, hasG := mapIntOpt(opts, "group")
	if hasO || hasG {
		uid, gid := -1, -1
		if hasO {
			uid = int(owner)
		}
		if hasG {
			gid = int(group)
		}
		if err := ops.Chown(path, uid, gid, true); err != nil {
			return err
		}
	}
	if xm, ok := mapMapOpt(opts, "xattr"); ok {
		for _, name := range xm.Keys() {
			v, _ := xm.Get(name)
			var payload []byte
			if b, isB := pure.AsBytes(v); isB {
				payload = b
			} else {
				s, serr := v.AsConcreteString()
				if serr != nil {
					return fmt.Errorf("touch: xattr %q value must be a String or Bytes, got %s", name, v.Parent())
				}
				payload = []byte(s)
			}
			if err := ops.XattrSet(path, boruToHostXattr(name), payload); err != nil {
				return err
			}
		}
	}
	return nil
}

// mapMapOpt reads one map-valued key from an options map, reporting presence.
func mapMapOpt(opts core.Value, key string) (core.ReadMap, bool) {
	if !opts.Parent().Equal(core.TMap) || !core.IsConcrete(&opts) {
		return nil, false
	}
	m, _ := core.AsMap(opts)
	if m == nil {
		return nil, false
	}
	v, ok := m.Get(key)
	if !ok {
		return nil, false
	}
	inner, err := core.AsMap(v)
	if err != nil || inner == nil {
		return nil, false
	}
	return inner, true
}

// doTouchWord implements IO.touch (the chmod/utimes/truncate/touch setter).
// Returns the path.
func doTouchWord(args []core.Value, r *core.Registry, hasOpts bool) ([]core.Value, error) {
	path := extractPath(args[0])
	var opts core.Value
	if hasOpts {
		opts = args[1]
	}
	if err := applyTouch(praxis.EffectiveFileOps(r), path, opts, hasOpts); err != nil {
		return nil, r.BoruError("touch_error", fmt.Sprintf("touch: %v", err), "touch")
	}
	return []core.Value{returnPath(args[0])}, nil
}

func touchHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doTouchWord(args, r, false)
}

func touchOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doTouchWord(args, r, true)
}
