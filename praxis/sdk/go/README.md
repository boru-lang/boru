# boru API words

The API words of [boru](https://github.com/boru-lang/boru): `list`,
`create`, `load`, `update` and `remove` over an entity of a service's
API, and `prepare` and `direct`, which `boru:net` offers when its host
adds them. The words reach the service through an SDK that
[voxgig/udk](https://github.com/voxgig/udk) makes from the service's
model. A host that leaves the module out links no udk, and has none of
these words. Its package `model` is `boru:model`, which builds a
service's system model with [voxgig/model](https://github.com/voxgig/model);
a host offers it on its own.

```
go get github.com/boru-lang/boru/praxis/sdk/go
```

The import path ends in `/go`, like the repository's other modules; its
package is `sdk`. It depends on
[core](https://pkg.go.dev/github.com/boru-lang/boru/core/go), on
[praxis](https://pkg.go.dev/github.com/boru-lang/boru/praxis/go)'s root
package for the run's files and policy and on its `boru:net` for the
run's requests, on
[pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go) for the
conversions between a value and Go data, on
[check](https://pkg.go.dev/github.com/boru-lang/boru/check/go) for what
check mode reads of `prepare` and `direct`, and on
[voxgig/udk](https://pkg.go.dev/github.com/voxgig/udk/go), which brings
[voxgig/struct](https://pkg.go.dev/github.com/voxgig/struct/go). The
`model` package depends on
[voxgig/model](https://pkg.go.dev/github.com/voxgig/model/go) and
[aontu](https://pkg.go.dev/github.com/rjrodger/aontu/go) instead of
udk.

## Use

```go
r, err := core.NewRegistry()
if err != nil {
	return err
}
// basic.Register(r) and pure.Register(r) give a program its other words.
if err := sdk.Install(r); err != nil { // the entity words
	return err
}
praxis.SetHostFileOps(r, files)   // the models are read through the run's files
praxis.SetHostHTTPOps(r, httpOps) // and the requests go through the host's transport
sdk.SetRegistry(r, "models")      // the SDK for spec s reads models/local/s.json

// boru:net with prepare and direct:
r.Modules.Resolver = pure.NativeResolver(net.ModuleWith(sdk.NetWords()))
```

after which a program can say `list {kind:"api" spec:"shop"
entity:"order"}`. The SDK the word makes reads the model of the spec
`shop`, and asks the service for the entity `order`'s list. The
package's `Example` functions show these programs on a canned service,
and `go test` runs them.

`boru:model` is offered with a resolver of its own:

```go
praxis.SetHostFileOps(r, files) // a model's files are the run's
r.Modules.Resolver = pure.NativeResolver(model.Module())
```

after which `import "boru:model"` binds `Model`. `Model.new
{path:'model/model.jsonic'}` makes a model of a file (or `{src:'…'}` of
inline source), `Model.run` builds it once and answers `{ok errs runlog
model}`, and `Model.model` answers what the source unified to;
`Model.start` builds it and rebuilds it as its files change, until
`Model.stop`. A model's actions are boru functions the build calls with
the model.

The words take an API descriptor, `{kind:"api" spec:"shop"
entity:"order"}`, or an entity made from one, `make Entity {kind:"api"
spec:"shop" entity:"order"}`. Each word has a form that takes an
options map before the entity: `load {id:"o1"} order` loads the order
whose id is `o1`. `list` answers a list of the entity's records; the
other four answer what the service answers. `prepare` answers the
request an API descriptor names, its method, URL and headers, and sends
nothing; `direct` sends it, and answers the response as a map: `ok`,
`status`, `headers` and the body's JSON as `data`.

The same five words work on a table, a list of maps, as computation:
`list {status:"open"} orders` answers the rows whose `status` is
`"open"`, and `load` the first such row, or an error when none is.
`create` adds the row it is given, which needs an `id` no row has yet;
`update` merges the map it is given into the row with the map's `id`,
and `remove` takes that row out. Each answers the new table. On a
record type the words answer an empty table, and `load` an empty map.

## What a host should know

- **The model is read through the run's files.** An SDK the words make
  reads its spec's model, `<dir>/local/<spec>.json` under the directory
  `SetRegistry` names, through the run's file operations: the file
  policy, the mounts and the host's file system apply as they do to
  `IO.read`. A read the policy refuses refuses the word with the
  policy's code, and a registry without file operations refuses it with
  `capability_not_installed`. A model that is absent, or does not hold a
  JSON object, is an empty one. A registry `SetRegistry` was not called
  on refuses every spec nothing is planted for.
- **The requests go through boru:net.** Each request an SDK the words
  make sends goes through `boru:net`'s `Send`: the run's network policy,
  the host's transport, fetch's timeout and the run's context. A policy
  that refuses it refuses the word, in the word's name, and nothing is
  sent. The model chooses each request's path; the host and port are
  udk's base, `http://localhost:8901`, which a model cannot set.
- **A model says how to read a response.** udk takes what a word answers
  from the response only where the model's target says how, in its
  `transform.res`: ``"transform":{"res":"`body`"}`` takes the body. Without
  it a `list` answers no entities, and the other words take nothing from
  the response.
- **A planted SDK is the host's.** `SetSDK` plants an SDK for a spec, one
  with udk's `Entity`, `Prepare` and `Direct` methods, such as a
  `*udk.UniversalSDK`. The words use it as it is: it reads its model and
  sends its requests however the host built it, past the run's policy.
  The words pass over a planted value that lacks those methods.
- **SDKs belong to a run.** An SDK the words make is cached on the
  registry it was made for. A fork of the registry starts with no SDKs,
  so no run's SDK sends in another's name.
- **A model's files are the run's.** `boru:model` reads a model's
  source and writes its `<base>/<name>.json` through the run's file
  operations. An inline source is written the same way, to a new
  scratch directory in the system's temp directory, which is its base
  and which nothing removes; a dry run (`dryrun:true`) keeps every
  write in memory.
  An aontu include, `@"path"`, is read by aontu itself, from the disk,
  so a source that may include a file is refused unless the run's file
  access is unrestricted (no policy, mount or in-memory file system);
  an include that is allowed is read against the model's base
  directory.
- **No 32-bit build.** voxgig/struct v0.1.2, which udk brings, does not
  compile for a 32-bit platform, so neither does this module's root
  package. The `model` package links no udk and builds there.
- **Linking.** The package imports praxis's root and `boru:net`, which
  link `net`, `crypto/tls` and `net/http`. Added to a host that already
  offers praxis's files and `boru:net` (linux/amd64), the module adds
  about 2.0 MB to a stripped binary and under 0.1 ms to its start. The
  `model` package, added to a host that offers praxis's files, adds
  about 0.8 MB and 0.4 ms, nearly all of it aontu's own package
  initialisation.

## Status

The module holds the words and `boru:model`, which came from lang
(design/CLI-BASE-LAYER.0.md §3.6). lang installs the words in every
registry it builds, offers `boru:net` with `prepare` and `direct`, and
offers `boru:model`, as it always has. The module is at major version
zero, and a release may change its API. It needs Go 1.27 or newer. Its
root package builds, with cgo off, for linux/amd64 and linux/arm64, darwin
and windows on amd64 and arm64, freebsd/amd64, js/wasm and wasip1/wasm,
and not for linux/386 or linux/arm (above); the `model` package builds for
those too. CI compiles every package for each platform it builds for
(`scripts/tiers.sh`).

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
