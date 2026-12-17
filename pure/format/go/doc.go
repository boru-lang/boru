// Package format holds the formats boru reads a value from and writes a
// value as: the readers, which turn a document's text into values; the
// writers, which turn a value into text; and the table of formats by name
// that a host offers its words.
//
// It is a pure module (ADR-017): what it does, it computes from its
// arguments. It opens no file and reads no stream. A host reads a
// document's text, hands it in, and writes out the text it gets back;
// `make purity-gate` holds the module to that.
//
// The pieces:
//
//   - [Format], a named representation: Decode, from text to values, and
//     Encode, from a value to text. [DefaultFormats] is the table the
//     package offers: text, lines, json, jsonic, csv and tsv, which read and
//     write, and the readers of the tabnas family that those leave out —
//     ini, json5, jsonc, toml, yaml, xml, zon, markdown and feed — which
//     only read ([ReadOnlyFormat]; their Encode answers an error
//     [IsReadOnlyFormatErr] recognises). [DefaultExtensions] maps a file's
//     extension to the name of its format.
//   - [TabnasKinds], the readers built on the tabnas parser family, each a
//     [TabnasKind]: its parser and the conversion of what the parser
//     answers into a value. [TabnasFormat] makes one a Format, and
//     [OptsToMap] turns a program's options value into the map a reader
//     takes.
//   - [EmitKinds], the writers — json, jsonic, yaml, csv, tsv, toml, ini
//     and xml — each an [EmitKind]. [NaturalEmitKind] names the writer a
//     value's type calls for, [EmitOptsSchema] the options a writer reads,
//     and [EncodeJSON] writes JSON for a word that names itself in a
//     refusal.
//   - Three packages under it. Package modules holds the native modules
//     over the readers and the writers: boru:emitlang, which gives the
//     emit word its kinds (modules.EmitLang), and boru:parselang, which
//     gives the parse word its kinds, the tabnas readers' and then a
//     host's own (modules.ParseLang, modules.ParseLangWith); modules.All
//     answers both. modules.NewEmitLangFn and modules.NewParseLangFn make
//     a host's own writer and parser values a program can name in a
//     kind's place. Package grammar holds boru:parse, which builds a
//     parser from a grammar a program gives (grammar.Parse), apart so
//     that only a host that offers it links the ABNF reader. Package
//     normalize holds normalize.Unicode, the Unicode normaliser over
//     golang.org/x/text/unicode/norm that a host gives boru:string-util
//     (pure/go/modules.StringUtilWith). A host links each only when it
//     imports it.
//
// A value is bounded by nothing where it is built, and a document is as
// deep as its text, so the readers and the writers walk nested data on the
// kernel's count (core.ValueWalk): data nested past core.MaxValueDepth is
// refused with `evaluation_limit`, never left to overflow the Go stack,
// which no recover() catches.
//
// What reaches outside the run is the host's. A jsonic document's @"path"
// references are resolved by the [JsonicFormat] Resolver the host gives it,
// and with none, nothing is resolved. The language keeps the host's side:
// its registry of formats, the resolver that reads through its file
// capability, the read and write words, and the parse kind it adds to
// boru:parselang, aontu, whose reader reads an include from the disk
// itself, so the language refuses one unless the run's file access is
// unrestricted.
//
// The package keeps no state: it has no package variable, and builds
// nothing at init. Its readers and writers may run on several goroutines
// at once, but for the yaml reader, whose parser the tabnas yaml module
// shares across the process (NUR556).
package format
