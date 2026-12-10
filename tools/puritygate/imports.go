package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// allowedStd are the standard-library packages a pure package may import:
// the ones that cannot act on their own. None of them opens a file, reads
// the environment or the clock, draws randomness, reaches the network,
// starts a process or touches a terminal; what they read and write is
// what their caller hands them. fmt is here for its string forms: the
// analyser refuses the functions that use the process's own streams
// (Print, Scan and their kin).
//
// The list grows by a reviewed change, with the reason a new package
// cannot act. os, time, math/rand, crypto/rand, runtime, unsafe, syscall,
// log, path/filepath, io/fs and net/… stay off it: each can act, or reads
// the machine.
var allowedStd = map[string]bool{
	// Text, numbers and values.
	"bufio": true, "bytes": true, "cmp": true, "errors": true, "fmt": true,
	"html": true, "io": true, "iter": true, "maps": true, "math": true,
	"math/big": true, "math/bits": true, "math/cmplx": true, "path": true,
	"reflect": true, "regexp": true, "regexp/syntax": true, "slices": true,
	"sort": true, "strconv": true, "strings": true, "text/scanner": true,
	"text/tabwriter": true, "unicode": true, "unicode/utf16": true,
	"unicode/utf8": true,
	// Encodings of the bytes the caller holds.
	"encoding": true, "encoding/base32": true, "encoding/base64": true,
	"encoding/binary": true, "encoding/csv": true, "encoding/hex": true,
	"encoding/json": true, "encoding/xml": true,
	// Digests of the caller's bytes.
	"hash": true, "hash/adler32": true, "hash/crc32": true, "hash/crc64": true,
	"hash/fnv": true, "crypto/hmac": true, "crypto/md5": true,
	"crypto/sha1": true, "crypto/sha256": true, "crypto/sha3": true,
	"crypto/sha512": true, "crypto/subtle": true,
	// Containers.
	"container/heap": true, "container/list": true, "container/ring": true,
	// A run's own cancellation, and the locks a marked cache takes.
	"context": true, "sync": true, "sync/atomic": true,
	// Data compiled into the binary.
	"embed": true,
}

// checkImports returns a problem for each import a non-test Go file of
// the module at dir makes that a pure package may not. Every file counts,
// whatever platform its build constraints name, but for one that no build
// includes (`//go:build ignore`); a directory that holds a module of its
// own is that module's, and checked as itself.
func checkImports(root, dir string, family []string) ([]string, error) {
	base := filepath.Join(root, filepath.FromSlash(dir))
	fset := token.NewFileSet()
	var problems []string
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == base {
				return nil
			}
			if skippedDir(d.Name()) {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly|parser.ParseComments)
		if err != nil {
			return err
		}
		if buildIgnored(f) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if why := refusedImport(p, family); why != "" {
				problems = append(problems, fmt.Sprintf("%s imports %s: %s", filepath.ToSlash(rel), p, why))
			}
		}
		return nil
	})
	return problems, err
}

// buildIgnored reports whether f is a file no build includes: one whose
// build constraint is `//go:build ignore`, as generators are.
func buildIgnored(f *ast.File) bool {
	for _, g := range f.Comments {
		if g.Pos() > f.Package {
			break
		}
		for _, c := range g.List {
			if strings.TrimSpace(c.Text) == "//go:build ignore" {
				return true
			}
		}
	}
	return false
}

// refusedImport says why a pure package may not import p, or returns ""
// when it may. family is the third-party modules the package's family may
// require.
func refusedImport(p string, family []string) string {
	switch {
	case allowedStd[p], kernelPackage(p), strings.HasPrefix(p, boruPrefix+"pure/"):
		return ""
	case p == "C":
		return "cgo links the C library, and a pure package links no code that can act"
	case strings.HasPrefix(p, boruPrefix):
		return "a pure package imports the kernel's packages and pure ones only"
	case familyPackage(p, family):
		return ""
	case !strings.Contains(strings.Split(p, "/")[0], "."):
		return "a standard-library package that can act, or one not on the gate's list of those that cannot (allowedStd, tools/puritygate/imports.go)"
	default:
		return "a third-party package that is not its family's (" + familiesFile + ")"
	}
}

// kernelPackage reports whether p is a package of a kernel module.
func kernelPackage(p string) bool {
	for _, m := range kernelModules {
		if p == boruPrefix+m || strings.HasPrefix(p, boruPrefix+m+"/") {
			return true
		}
	}
	return false
}

// familyPackage reports whether p is a package of one of the modules in
// family.
func familyPackage(p string, family []string) bool {
	for _, m := range family {
		if p == m || strings.HasPrefix(p, m+"/") {
			return true
		}
	}
	return false
}
