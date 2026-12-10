package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
)

// boruPrefix is the import-path prefix of the repository's modules.
const boruPrefix = "github.com/boru-lang/boru/"

// kernelModules are the boru modules, besides the pure ones, that a pure
// module may require: the kernel, its parser and its static checker. Their
// own requirements are the third-party code a pure module may link.
var kernelModules = []string{"core/go", "parser/go", "check/go"}

// familiesFile names, for each pure family, the third-party modules it
// may require beyond the kernel's own.
const familiesFile = "tools/puritygate/families.tsv"

// pureModules returns the directory of every module under root's pure/
// directory — each directory with a go.mod — relative to root, sorted.
// A testdata directory, and one whose name starts with "." or "_", is
// passed over, as the go tool passes them over.
func pureModules(root string) ([]string, error) {
	var mods []string
	base := filepath.Join(root, "pure")
	if _, err := os.Stat(base); err != nil {
		return nil, err
	}
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != base && skippedDir(d.Name()) {
			return filepath.SkipDir
		}
		if !d.IsDir() && d.Name() == "go.mod" {
			rel, err := filepath.Rel(root, filepath.Dir(path))
			if err != nil {
				return err
			}
			mods = append(mods, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(mods)
	return mods, err
}

// skippedDir reports whether the go tool passes over a directory of this
// name when it lists packages.
func skippedDir(name string) bool {
	return name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// readModFile parses the go.mod in dir, under root.
func readModFile(root, dir string) (*modfile.File, error) {
	path := filepath.Join(root, filepath.FromSlash(dir), "go.mod")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return modfile.Parse(path, data, nil)
}

// kernelRequirements is every module the kernel modules require, directly
// or indirectly: the third-party code a pure module links already.
func kernelRequirements(root string) (map[string]bool, error) {
	reqs := map[string]bool{}
	for _, dir := range kernelModules {
		f, err := readModFile(root, dir)
		if err != nil {
			return nil, err
		}
		for _, r := range f.Require {
			reqs[r.Mod.Path] = true
		}
	}
	return reqs, nil
}

// readFamilies reads families.tsv: for each family module's directory,
// the third-party modules it may require besides the kernel's. A row that
// names no module under pure/ is an error: the file says what each family
// brings, and a row for a family that is gone says something false.
func readFamilies(root string, mods []string) (map[string][]string, error) {
	data, err := os.ReadFile(filepath.Join(root, familiesFile))
	if err != nil {
		return nil, err
	}
	families := map[string][]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		dir, list, ok := strings.Cut(text, "\t")
		if !ok || strings.TrimSpace(list) == "" {
			return nil, fmt.Errorf("%s:%d: a row is <module directory><TAB><module>,<module>…, got %q", familiesFile, line, text)
		}
		dir = strings.TrimSpace(dir)
		if !slices.Contains(mods, dir) {
			return nil, fmt.Errorf("%s:%d: %s is no module under pure/", familiesFile, line, dir)
		}
		if _, dup := families[dir]; dup {
			return nil, fmt.Errorf("%s:%d: %s has a row already", familiesFile, line, dir)
		}
		for _, m := range strings.Split(list, ",") {
			if m = strings.TrimSpace(m); m != "" {
				families[dir] = append(families[dir], m)
			}
		}
	}
	return families, sc.Err()
}

// checkRequirements returns a problem for each module the go.mod in dir
// requires that a pure module may not: a boru module that is neither the
// kernel's nor a pure one, or a third-party module that neither the kernel
// nor the module's family list (family) requires.
func checkRequirements(root, dir string, kernel map[string]bool, family []string) ([]string, error) {
	f, err := readModFile(root, dir)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, r := range f.Require {
		path := r.Mod.Path
		if rel, ok := strings.CutPrefix(path, boruPrefix); ok {
			if slices.Contains(kernelModules, rel) || strings.HasPrefix(rel, "pure/") {
				continue
			}
			problems = append(problems, fmt.Sprintf(
				"%s/go.mod requires %s: a pure module requires the kernel (%s) and pure modules only",
				dir, path, strings.Join(kernelModules, ", ")))
			continue
		}
		if kernel[path] || slices.Contains(family, path) {
			continue
		}
		problems = append(problems, fmt.Sprintf(
			"%s/go.mod requires %s, which the kernel does not: a pure module links no third-party code but the kernel's, and a family's own as %s names it",
			dir, path, familiesFile))
	}
	return problems, nil
}
