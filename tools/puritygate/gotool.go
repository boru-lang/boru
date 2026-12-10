package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// banned are the packages a pure module's closure may not reach: those
// that open connections, start or signal processes, talk to a database,
// speak TLS or load plugins, and runtime/cgo, which links the C library.
var banned = []string{"net", "net/http", "os/exec", "os/signal", "database/sql", "crypto/tls", "plugin", "runtime/cgo"}

// platforms are the targets whose closures the gate reads: this
// machine's (""), and one of each family a CLI is built for, since a file
// built for one platform alone could import more there.
var platforms = []string{"", "linux/amd64", "darwin/arm64", "windows/amd64"}

// goTool runs the go tool in dir with cgo on, for platform ("goos/goarch",
// or "" for this machine's), and returns its standard output.
func goTool(dir, platform string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	if goos, goarch, ok := strings.Cut(platform, "/"); ok {
		cmd.Env = append(cmd.Env, "GOOS="+goos, "GOARCH="+goarch)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return out, nil
}

// checkClosure returns a problem for each banned package, and each package
// with cgo files, that a package of the module at dir reaches, on any of
// the platforms, naming the chain of imports that reaches it.
func checkClosure(root, dir string) ([]string, error) {
	f, err := readModFile(root, dir)
	if err != nil {
		return nil, err
	}
	if f.Module == nil {
		return nil, fmt.Errorf("%s/go.mod has no module directive", dir)
	}
	modPath := f.Module.Mod.Path
	found := map[string][]string{} // a problem → the platforms it was found on
	for _, platform := range platforms {
		name := platform
		if name == "" {
			name = "this machine"
		}
		out, err := goTool(filepath.Join(root, filepath.FromSlash(dir)), platform,
			"list", "-deps", "-f", "{{.ImportPath}}:{{if .CgoFiles}}cgo{{end}}:{{range .Imports}} {{.}}{{end}}", "./...")
		if err != nil {
			return nil, err
		}
		graph, cgo, roots, err := readGraph(out, modPath)
		if err != nil {
			return nil, err
		}
		for _, r := range roots {
			for _, b := range append(append([]string(nil), banned...), cgo...) {
				if chain := importChain(graph, r, b); chain != nil {
					what := b
					if !slices.Contains(banned, b) {
						what = b + ", which has cgo files"
					}
					msg := fmt.Sprintf("%s reaches %s: %s", r, what, strings.Join(chain, " → "))
					found[msg] = append(found[msg], name)
				}
			}
		}
	}
	var problems []string
	for msg, on := range found {
		problems = append(problems, fmt.Sprintf("%s (%s)", msg, strings.Join(on, ", ")))
	}
	sort.Strings(problems)
	return problems, nil
}

// readGraph reads the output of `go list -deps` in the format checkClosure
// asks for: each package's imports, the packages with cgo files, and the
// packages of the module modPath. A package that uses cgo imports the
// pseudo-package "C", which the go tool links as runtime/cgo.
func readGraph(out []byte, modPath string) (graph map[string][]string, cgo, roots []string, err error) {
	graph = map[string][]string{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), ":", 3)
		if len(parts) != 3 {
			return nil, nil, nil, fmt.Errorf("go list: unexpected line %q", sc.Text())
		}
		path, deps := parts[0], strings.Fields(parts[2])
		for i, d := range deps {
			if d == "C" {
				deps[i] = "runtime/cgo"
			}
		}
		graph[path] = deps
		if parts[1] == "cgo" && !slices.Contains(banned, path) {
			cgo = append(cgo, path)
		}
		if path == modPath || strings.HasPrefix(path, modPath+"/") {
			roots = append(roots, path)
		}
	}
	if len(roots) == 0 {
		return nil, nil, nil, fmt.Errorf("go list: no package of %s", modPath)
	}
	return graph, cgo, roots, sc.Err()
}

// importChain is the shortest chain of imports from root to target in
// graph, or nil when root does not reach target.
func importChain(graph map[string][]string, root, target string) []string {
	from := map[string]string{root: ""}
	queue := []string{root}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if p == target {
			var chain []string
			for ; p != ""; p = from[p] {
				chain = append([]string{p}, chain...)
			}
			return chain
		}
		for _, q := range graph[p] {
			if _, seen := from[q]; !seen {
				from[q] = p
				queue = append(queue, q)
			}
		}
	}
	return nil
}

// checkCalls runs the analyser (calls.go) over the module at dir, as go
// vet's vet tool — the binary at vettool, which is this one — and returns
// each finding. go vet exits non-zero when its tool reports, so the
// findings are read from its output, each file named from the root.
func checkCalls(root, dir, vettool string) ([]string, error) {
	cmd := exec.Command("go", "vet", "-vettool="+vettool, "./...")
	cmd.Dir = filepath.Join(root, filepath.FromSlash(dir))
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil, nil
	}
	var problems []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "go: downloading ") {
			continue
		}
		if file, _, ok := strings.Cut(line, ":"); ok && strings.HasSuffix(file, ".go") && !filepath.IsAbs(file) {
			line = dir + "/" + strings.TrimPrefix(line, "./") // go vet names a file from the module's directory
		}
		problems = append(problems, line)
	}
	if len(problems) == 0 {
		return nil, fmt.Errorf("go vet: %v\n%s", err, out)
	}
	return problems, nil
}
