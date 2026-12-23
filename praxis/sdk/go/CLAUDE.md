# praxis/sdk/go — API words CLAUDE.md

The `sdk` module (`github.com/boru-lang/boru/praxis/sdk/go`, package
`sdk`) is boru's API words: the entity words — `list`, `create`, `load`,
`update` and `remove` — and `prepare` and `direct`, which `boru:net`
offers when its host adds them. The words reach a service through an SDK
made from the service's model, voxgig/udk's. Its package `model` is
`boru:model`, which builds a service's system model with voxgig/model:
it unifies `.jsonic` source with aontu and runs a program's actions over
the result, once or in a watch loop. It is a module of the praxis
family beside `praxis/go`, whose root package it imports for the run's
file operations and policy, and whose `boru:net` (`modules/net`) its SDKs
send their requests through. It sits below `lang`:

```
core/go  ←  praxis/go  ←  praxis/sdk/go  ←  lang/go  ←  cmd/go
```

The words came from `lang/go/native` in item `praxis-sdk`'s first slice,
and `boru:model` from `lang/go/modules` in its second
(design/CLI-BASE-LAYER.0.md §3.6). The module also imports `check/go`,
for the check-mode mirror of `prepare` and `direct`, and `pure/go`, for
the conversions between a value and Go data.

## A leaf a host may leave out

The module is the one part of the language that links voxgig/udk, and
voxgig/struct with it. A host that offers praxis without this module
links neither, and `test/go/tiergate`'s `TestPraxisLinksNoUDK` holds that
on every platform it builds for. So nothing in `praxis/go` may import
this module, and nothing here may grow a dependency a praxis host would
then link. `boru:net` takes `prepare` and `direct` from its host
(`net.ModuleWith(sdk.NetWords())`) because of this: the module that
holds them links udk, and `boru:net` must not.

`boru:model` is a package of its own for the same reason: a host offers
it with a resolver (`pure.NativeResolver(model.Module())`) or links none
of it. It links voxgig/model and aontu and not udk, and the root package
links neither of those, so a host may take the entity words without the
model builder, or the model builder without udk.

A host that leaves the module out has none of the entity words: not the
table and record forms either, which are pure computation but are the
same words. `lang` installs the set in every registry it builds
(`native/register.go` calls `sdk.Install`), points the SDKs at the
registry directory (`boru.go` calls `sdk.SetRegistry`), offers
`boru:net` with the API words (`modules/net_host.go`), and offers
`boru:model` among the layers' modules (`modules/modules.go`).

## What lives here

- `doc.go` — the package comment.
- `install.go` — `Install` (the set `praxis/sdk`), `NetWords` (prepare
  and direct with their pages, for `net.ModuleWith`), `SetRegistry` (the
  kernel's `Manager` slot) and `SetSDK` (the kernel's `SDKCache`).
- `natives.go` — the entity words' signatures, every form of each.
- `list.go`, `create.go`, `load.go`, `update.go`, `remove.go` — each
  word's handlers: the entity forms, the API-descriptor forms, the table
  forms and the record forms.
- `prepare.go`, `direct.go`, `api_natives.go` — `prepare` and `direct`,
  `APINatives`, and the check-mode mirror that refuses a descriptor that
  cannot name an SDK.
- `sdk_helper.go` — `ValidateAPIDescriptor` (the descriptor's pure
  checks, which the mirror shares), `getSDK` (the SDK cache, then the
  manager), the merging of an options map into a request, and the
  conversion of an SDK's answer to values.
- `sdk_bound.go` — the SDK the words make, bound to the run that asked
  for it (NUR565): `readSDKModel`, `boundSDK` and `boundEntity`, and
  `sdkCall`, which sends each request through `netmod.Send`.
- `seams.go` — `sdkClient`, the three methods the handlers use of an
  SDK, which a planted one must have.
- `value_map.go` — `valueToMap`, a Map to Go data, refused past
  `core.MaxValueDepth`.
- `model/` — package `model`, `boru:model`. `model.go`: `Module`, the
  build (a home of the module's own, `pure.ModuleHome`, where `Model` is
  minted and the five words' natives are registered and wrapped), the
  words' handlers, `modelResolver` (aontu over a model's source, its
  include refused or read against the model's base) and `fileOpsFS`
  (voxgig's file system seam over the run's file operations). `docs.go`:
  each word's summary and examples. Its tests: `model_test.go` (the
  words, on a memory file system), `include_test.go` (the resolver, a
  refused include, an include read against the base), `depth_test.go`
  (args and actions past `core.MaxValueDepth`), `module_test.go` (the
  exports and their signatures, the type's owner, a home that cannot be
  made), `docs_test.go` (the docs ratchet, and each example run),
  `example_test.go` and `helpers_test.go` (a registry built without
  lang).
- Tests: `programs_test.go` (the words as programs reach them, on a
  registry built as the language builds its own, with an SDK planted
  that records what it is asked), `sdk_bound_test.go` (the bound SDK:
  the model read through the run's files, requests through its policy,
  transport and context), `entity_test.go`, `list_test.go`,
  `record_test.go`, the `*_seam*_test.go` files (each handler's arms
  through a fake SDK), the depth tests, and `helpers_test.go`
  (`testRegistry`, `seam5Reg`, `seam5Run`).

## Rules that bite

- **boru:model's type is its own.** `build` mints `Model` on the
  module's home, whose mint owner is `boru:model`, after taking the
  importing registry's id counter (`AdoptSeqFrom`), so the id is one the
  importer never hands out again. A program cannot extend a core word
  with a signature on `Model` (`extend_owner`), as it cannot on any
  module's type.
- **A model's files are the run's.** Every read and write a model's
  build makes goes through `fileOpsFS` over `praxis.EffectiveFileOps`,
  chosen when the model is made: a watched model rebuilds on a goroutine
  of its own, which must not read the registry. An inline source is
  written through the same file operations, to a new scratch directory
  under `os.TempDir()` that nothing removes (a dry run keeps the writes
  in memory). The one read that does not go through them is an aontu
  include, which aontu makes itself: a source with an `@` in it is
  refused unless the run's file access is unrestricted
  (`praxis.AontuIncludesRefused`, NUR560), and an include that is
  allowed is read against the model's base directory (`aontuGenerate`),
  never by changing the process's working directory.
- **Model.stop answers nothing.** Its wrapper declares an empty list of
  results, not nil: the check pass reads nil as "unknown".

- **An SDK the words make is the run's.** `getSDK` makes a `boundSDK`
  the first time a word names a spec. It reads the model through the
  run's file operations (`praxis.EffectiveFileOps`), so the file policy
  and mounts apply, and each request goes through `netmod.Send`: the
  network policy, the host's transport, fetch's timeout and the run's
  context, in the name of the word asking (`sdkCall.word`). Never give
  udk a fetcher, a file read or an HTTP client of its own: that is the
  path NUR565 closed.
- **udk's base.** A bound SDK sends to udk's base,
  `http://localhost:8901`, from its built-in config; a model chooses a
  request's path, not its host or port.
- **A model says how to read a response.** udk takes what a word answers
  from the response only where the model's target says how, in its
  `transform.res` (``"transform":{"res":"`body`"}`` takes the body, as
  udk's own sample models and `example_test.go`'s do). Without it a
  `list` answers no entities, and the other words take nothing from the
  response.
- **A planted SDK is the host's.** `SetSDK` puts what the host gives
  in the cache, and the words use it as it is: it reads its model and
  sends its requests however the host built it. The words pass over a
  planted value that is not an `sdkClient`, as if nothing were planted.
- **A fork starts with no SDKs.** The kernel gives a fork an empty
  `SDKCache`, so an SDK bound to one run is never used by another. Keep
  it so: a bound SDK holds its registry.
- **No manager, no SDK.** On a registry `SetRegistry` was not called on,
  a spec with nothing planted is refused (`no manager configured`).
- **The model's file is optional.** A spec whose model file is absent,
  cannot be read for any reason but the two below, or does not hold a
  JSON object gets an empty model: udk then answers with what an empty
  model allows. A read the policy refuses is refused with the policy's
  code, and one on a registry with no file operations installed with
  `capability_not_installed` (`readSDKModel`).
- **Argument order.** The opts forms take the options map first:
  `list {id:"one"} p` binds `args[0]` to the options and `args[1]` to
  the entity (AGENTS.md, "Argument order").
- **What a word sends is bounded.** A Map nested past
  `core.MaxValueDepth` is refused with `evaluation_limit` before it is
  sent (`valueToMap`, `buildFetchArgs`), rather than sent with a marker
  in it.
- **32 bits.** voxgig/struct v0.1.2, which udk brings, does not build
  for a 32-bit platform, so neither does this module's root package, nor
  `lang` with it: neither module is in the Makefile's
  `KERNEL_32_MODULES`. The `model` package links no udk and builds
  there.
- **Coverage.** The module's own tests cover every reachable statement
  (ADR-008); `make cover-gate` checks it.
