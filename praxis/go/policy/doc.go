// Package policy implements boru's capability-scoped permissions model.
//
// A Policy is a compiled, evaluable permission profile: a set of
// scopes (engine, modules, fileops, network, sqlite, formats, env,
// process, clock, and the special "global" hard-cap scope), each
// carrying a default decision and an ordered list of rules. The
// policy is consulted by:
//
//   - the engine dispatch loop, before invoking a kernel word;
//   - the module resolver, before loading a module;
//   - the module-export dispatch path, before invoking an export;
//   - each permissioned capability wrapper, before delegating to
//     the underlying I/O (FileOps, FormatRegistry, the table store, …).
//
// The package depends on the parser alone, which reads a profile. The
// language depends on it, never the reverse, and the kernel not at
// all: the engine's dispatch asks the installed policy through
// one-method interfaces of its own (core.WordChecker and
// core.ModuleCallChecker), which Compiled satisfies.
//
// A fileops check's path arguments, `path` and `to`, are matched in clean
// form (CleanPath): `.` and `..` resolved lexically, so a rule over a tree
// is not left by `..`. A wrapper that checks a path should operate on
// CleanPath's form too, as the language's does, so the file the rule
// admitted is the file the operation reaches.
//
// Defaults are allow-everything: a *lang.Boru with no policy runs
// without any check, and any absent scope in a policy is treated as
// allow-all. Permissions are opt-in; existing callers are
// unaffected. See design/PERMISSIONS.10.md for the full
// design document.
package policy
