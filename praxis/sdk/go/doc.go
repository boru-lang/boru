// Package sdk is boru's API words: the words that reach a service through
// an SDK made from the service's model.
//
// [Install] adds the entity words, list, create, load, update and remove,
// as the set "praxis/sdk". Each word works on one of three things:
//
//   - an SDK entity: an Entity value, or an API descriptor, a Map such as
//     {kind:"api" spec:"shop" entity:"order"}. The word asks the SDK made
//     for the spec to list, create, load, update or remove the entity's
//     records. An options Map before it goes into the request's query
//     (list, load, remove) or its data (create, update).
//   - a table, a List of Maps. The word answers a new table, or for load
//     the row that matches, and changes no table it is given.
//   - a record type, which holds no rows: the word answers an empty
//     table, or for load an empty Map.
//
// [NetWords] is prepare and direct, the words boru:net adds after fetch
// when a host offers them (net.ModuleWith): prepare builds a request from
// an API descriptor without sending it, and direct builds and sends it.
// [APINatives] is the same two words for a host that installs them some
// other way.
//
// The SDK for a spec is udk's (github.com/voxgig/udk/go), made the first
// time a word names the spec and kept in the registry's SDK cache, which
// a fork of the registry starts empty. [SetRegistry] tells a registry
// where the models are: a spec's model is <path>/local/<spec>.json. A
// host can plant an SDK of its own for a spec with [SetSDK]. On a
// registry SetRegistry has not been called on, the words make no SDK: a
// spec with none planted is refused.
//
// An SDK the words make is bound to the run that asked for it. Its model
// is read through the run's file operations, so the run's file policy and
// mounts apply, and its requests go through boru:net's Send: the run's
// network policy first, then the host's HTTP transport, fetch's timeout
// and the run's context. A refusal, a cancelled run or a failed exchange
// reaches the program as a coded error in the asking word's name, as
// fetch's would. An SDK a host plants is the host's own: it sends through
// whatever transport the host gave it.
//
// A Map the words hand to an SDK nested past core.MaxValueDepth is
// refused with evaluation_limit, rather than sent with a marker in it.
//
// boru:model, which builds a service's system model with voxgig/model,
// is this module's package model (praxis/sdk/go/model), which a host
// offers on its own and which links no udk.
package sdk
