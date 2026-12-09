# boru command

`boru`, the command-line tool of [boru](https://github.com/boru-lang/boru):
it runs boru programs, checks and formats them, starts a REPL, and builds a
program into an executable of its own.

## Install

Until the first release is tagged, build it from a clone: the module
carries local `replace` directives, so `go install …@latest` does not work
yet. It needs Go 1.27 or newer.

```bash
git clone https://github.com/boru-lang/boru
cd boru/cmd/go
go install ./boru
boru -version
```

## Use

```bash
boru                                  # start the REPL
boru script.boru                      # run a file
boru do 'add 1 2'                     # run one expression
boru check script.boru                # check a program without running it
boru fmt script.boru                  # format a file in place
boru build script.boru -o tool        # build a program into an executable
boru help                             # the subcommands
boru describe                         # every built-in word, by category
```

A program runs with the access the `boru` process has: with no policy,
nothing confines its file words, `fetch` or its SQLite words. Give a
program you did not write a policy: `boru -perms sandbox script.boru` (or `BORU_POLICY=sandbox`
in the environment) runs it under the built-in sandbox profile, which refuses the network, writes to disk and
most modules. `boru run -h` lists the other flags, and
[CLI.md](https://github.com/boru-lang/boru/blob/main/CLI.md) describes
every subcommand.

## As a library

The module is the command, and its packages are internal. A Go program
that runs boru takes the language from
[lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go), or less of
it from [core](https://pkg.go.dev/github.com/boru-lang/boru/core/go) and
the modules beside it.

## Status

The command is at major version zero, and a release may change its
subcommands and flags.

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
