package praxis

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// NotInstalledFileOps is the sentinel FileOps returned by the
// EffectiveFileOps / HostFileOps fallbacks when the host policy has
// uninstalled the fileops capability. Every method returns a
// permission-denied-shaped error so consumer sites that forgot to
// nil-check still get a clean error instead of a nil deref.
//
// This is the "structural denial" pattern from PERMISSIONS.10 — the
// only FileOps reachable to handlers either does I/O or declines; it
// never crashes.
type NotInstalledFileOps struct{}

func (NotInstalledFileOps) ReadFile(path string) ([]byte, error) {
	return nil, capabilityNotInstalled("fileops", "read", path)
}

func (NotInstalledFileOps) WriteFile(path string, data []byte, perm os.FileMode) error {
	return capabilityNotInstalled("fileops", "write", path)
}

func (NotInstalledFileOps) MkdirAll(path string, perm os.FileMode) error {
	return capabilityNotInstalled("fileops", "mkdir", path)
}

func (NotInstalledFileOps) Stat(path string, follow bool) (capabilities.FileInfo, error) {
	return capabilities.FileInfo{}, capabilityNotInstalled("fileops", "stat", path)
}

func (NotInstalledFileOps) ReadDir(path string) ([]capabilities.FileInfo, error) {
	return nil, capabilityNotInstalled("fileops", "list", path)
}

func (NotInstalledFileOps) Remove(path string, recursive bool) error {
	return capabilityNotInstalled("fileops", "remove", path)
}

func (NotInstalledFileOps) Rename(oldPath, newPath string) error {
	return capabilityNotInstalled("fileops", "rename", oldPath)
}

func (NotInstalledFileOps) Symlink(target, linkPath string) error {
	return capabilityNotInstalled("fileops", "link", linkPath)
}

func (NotInstalledFileOps) Link(target, linkPath string) error {
	return capabilityNotInstalled("fileops", "link", linkPath)
}

func (NotInstalledFileOps) Chmod(path string, mode os.FileMode) error {
	return capabilityNotInstalled("fileops", "chmod", path)
}

func (NotInstalledFileOps) Chtimes(path string, atime, mtime time.Time) error {
	return capabilityNotInstalled("fileops", "chmod", path)
}

func (NotInstalledFileOps) Chown(path string, uid, gid int, follow bool) error {
	return capabilityNotInstalled("fileops", "chown", path)
}

func (NotInstalledFileOps) XattrGet(path, name string) ([]byte, error) {
	return nil, capabilityNotInstalled("fileops", "xattr-get", path)
}

func (NotInstalledFileOps) XattrSet(path, name string, value []byte) error {
	return capabilityNotInstalled("fileops", "xattr-set", path)
}

func (NotInstalledFileOps) XattrList(path string) ([]string, error) {
	return nil, capabilityNotInstalled("fileops", "xattr-list", path)
}

func (NotInstalledFileOps) XattrRemove(path, name string) error {
	return capabilityNotInstalled("fileops", "xattr-remove", path)
}

func (NotInstalledFileOps) TempFile(dir, pattern string) (string, error) {
	return "", capabilityNotInstalled("fileops", "temp", dir)
}

func (NotInstalledFileOps) TempDir(dir, pattern string) (string, error) {
	return "", capabilityNotInstalled("fileops", "temp", dir)
}

func (NotInstalledFileOps) Statfs(path string) (capabilities.FsInfo, error) {
	return capabilities.FsInfo{}, capabilityNotInstalled("fileops", "statfs", path)
}

func (NotInstalledFileOps) Truncate(path string, size int64) error {
	return capabilityNotInstalled("fileops", "write", path)
}

func (NotInstalledFileOps) ResolvePath(path string) (string, error) {
	// ResolvePath is pure path manipulation in real fileops; the
	// stub returns the input unchanged so callers that resolve a
	// path before deciding what to do don't trip up. The actual
	// read/write/mkdir still declines.
	return path, nil
}

// NotInstalledError is the stub's error, as a TYPE.
//
// It used to be a bare fmt.Errorf with the code written into the message
// as an `[boru/capability_not_installed]:` prefix — which errors.As cannot
// find, so a handler wrapping this error had nothing structured to read
// and the error reached the user carrying the WORD's code (or none at
// all). A code inside prose is a code no `case` arm can match.
type NotInstalledError struct{ scope, op, path string }

func (e *NotInstalledError) Error() string {
	return fmt.Sprintf("%s.%s denied: %s capability not installed (policy uninstalled it; path=%q)",
		e.scope, e.op, e.scope, e.path)
}

// capabilityNotInstalled builds the standard error returned by every
// stub method. Consumers reach the code with errors.As — see
// boru:io's fileOpError (modules/io/fileio.go).
func capabilityNotInstalled(scope, op, path string) error {
	return &NotInstalledError{scope: scope, op: op, path: path}
}

func (NotInstalledFileOps) Watch(path string, _ capabilities.WatchOpts) (<-chan capabilities.WatchEvent, func() error, error) {
	return nil, nil, capabilityNotInstalled("fileops", "watch", path)
}

func (NotInstalledFileOps) Open(path string, _ capabilities.OpenOpts) (capabilities.FileHandle, error) {
	return nil, capabilityNotInstalled("fileops", "open", path)
}

func (NotInstalledFileOps) Lock(path string, _, _ bool) (io.Closer, error) {
	return nil, capabilityNotInstalled("fileops", "lock", path)
}

func (NotInstalledFileOps) Mmap(path string, _ int64, _ int, _ bool) (capabilities.MmapRegion, error) {
	return nil, capabilityNotInstalled("fileops", "mmap", path)
}

// compile-time interface check.
var _ capabilities.FileOps = NotInstalledFileOps{}
