# The `import` Word

The `import` word brings external definitions into the current boru engine.
It is `pure`'s (`pure/go/module_import.go`), registered with the related
`module` and `export` words (`pure/go/module.go`). Finding and reading a
file is the host's: the loader the whole language installs is praxis's,
in `praxis/go/loader`.

## Signatures

### 1. Import all exports from a module descriptor

```
import module-desc
```

Takes a module descriptor (produced by the `module` word) and installs every
export as a `def` in the current scope.

```boru
def helpers [
  def greet ["hello"]
  export Greet {greet:greet}
] module

import helpers
Greet greet .       # → 'hello'
```

### 2. Import with renaming from a module descriptor

```
import [from to] module-desc            # single rename
import [[from1 to1] [from2 to2]] module-desc  # multiple renames
```

Installs only the listed exports, mapping each `from` name to a `to` name.

### 3. Import from a file

```
import "./utils.boru"
```

File paths must start with `/`, `./`, or `../`. Bare filenames like
`"utils.boru"` are rejected.

For `.boru` files, reads the file, parses it as boru, and runs it in an
**isolated module engine**. All `export`ed names become available as `def`s.

For data files, the content is parsed and pushed directly onto the stack:

| Extension | Behavior |
|---|---|
| `.json` | Parsed as JSON, pushes map or list |
| `.jsonic` | Parsed as jsonic, pushes map or list |
| `.csv` | Loaded as a table (same as `read`) |
| `.tsv` | Loaded as a table (same as `read`) |

```boru
import "./config.boru"       # installs exports as defs
import "./data.json"         # pushes a map/list onto the stack
import "./config.jsonic"     # same — pushes data value
import "./people.csv"        # loads CSV as a table
import "./data.tsv"          # loads TSV as a table
```

### 4. Import from a file with renaming

```
import [Orig Renamed] "./utils.boru"
import [[A AA] [B BB]] "./data.boru"
```

Same as file import, but only the listed exports are installed and each is
renamed. Renaming is **not supported** for data files
(`.json`/`.jsonic`/`.csv`/`.tsv`).

## Isolation

File imports run in a completely fresh engine:

- Internal `def`s inside the imported file do **not** leak into the parent.
- Parent `def`s are **not** visible inside the file's module.
- Only names declared with `export` are accessible after import.

```boru
# lib.boru
def secret 42
export Lib {x:1}

# main session
import "./lib.boru"
Lib x .       # → 1
secret        # → atom 'secret', not 42
```

## Export Resolution

When a module runs `export Foo {val:mydef}`, each value in the export map is
resolved through the module's def stacks **at export time**. So if `mydef`
was defined as `42`, the export map stores the value `42`, not the name.

```boru
# math.boru
def pi 3
def e 2
export Math {pi:pi, e:e}

# usage
import "./math.boru"
Math pi .     # → 3
Math e .      # → 2
```

## Data File Import

Data files are treated as pure data — no module execution:

```boru
import "./data.json"          # pushes parsed map/list
name .                         # access a field

import "./people.csv"         # loads as table
```

CSV/TSV imports read as the `read` word does (boru:io's `Read`), so tables
are stored in SQLite when available.

## Implementation

The words are `pure`'s (`pure/go/module.go`, `pure/go/module_import.go`);
what reaches outside the run is the host's, on the registry's module
registry (`core.ModuleRegistry`: `NewBody`, `Resolver`, `Loader`). The
loader the whole language installs is praxis's, in
`praxis/go/loader/loader.go`: `lang` installs it with `loader.Install`
(`lang/go/native/module_host.go`), giving it the constructor of the
registry a body runs on and the capability slots a body inherits.

| Function | Where | Role |
|---|---|---|
| `InstallModule()` | `pure/go/register.go` | Registers `module`, `export`, and `import` words |
| `RunModuleBody()` | `pure/go/module.go` | Runs a module body on the registry `Modules.NewBody` builds, collects exports |
| `Host.newBody()` | `praxis/go/loader/loader.go` | The `Modules.NewBody` that `loader.Install` sets: the body's registry, from the host's constructor, with the importer's capabilities and policy |
| `files` | `praxis/go/loader/loader.go` | The `Modules.Loader` (a `core.ModuleLoader`) that `loader.Install` sets |
| `isFilePath()` | `praxis/go/loader/loader.go` | Validates file path starts with `/`, `./`, or `../` |
| `isDataFile()` | `praxis/go/loader/loader.go` | Checks extension for data files (json, jsonic, csv, tsv) |
| `installExports()` | `pure/go/module_import.go` | Installs exports as defs (with optional name filter) |
| `installRenamedExports()` | `pure/go/module_import.go` | Handles rename lists (single pair or list of pairs) |
| `loadFileModule()` | `praxis/go/loader/loader.go` | Reads file, parses as boru, runs as module |
| `loadDataFile()` | `praxis/go/loader/loader.go` | Reads a data file as the `read` word does (boru:io's `Read`) |
| `resolveModuleExport()` | `pure/go/module.go` | Resolves export values through module def stacks |
