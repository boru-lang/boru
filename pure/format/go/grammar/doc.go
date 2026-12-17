// Package grammar holds boru:parse, the format family's native module that
// builds a parser from a grammar a program gives: ABNF text, declarative
// rules, fixed tokens, lexer matchers and the actions that say what a match
// answers. It is built on the tabnas parser engine and its ABNF reader.
//
// [Parse] makes the module, a [pure.NativeModule]. A host offers it, with
// the family's other modules or on its own, through a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(grammar.Parse(), modules.ParseLang())
//
// after which `import "boru:parse"` binds the Parse namespace. A program
// mints a grammar (`Parse.grammar`), builds it up, and finalizes it with
// `Parse.parser` into a parser value, which the `parse` word takes in a
// kind's place: `parse (Parse.parser g) 'inc'`. The parser value needs no
// import of boru:parselang; it resolves its source as boru:parselang's
// parsers do (a String, or a {src:…} map).
//
// The module is a package of its own, beside package modules, so that only
// a host that offers it links the ABNF reader: the abnf and bnf packages
// build their tables when the program starts, which a package a host
// imports and never calls would still cost it.
//
// The module holds no state between imports: every import builds it afresh
// over its own home registry, and the count that names the parsers a home
// finalizes is the home's own. Its `ParseGrammar` type is owned by the
// module, so a program cannot extend a built-in word such as `size` on it
// (`extend_owner`).
package grammar
