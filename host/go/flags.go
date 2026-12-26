package host

import (
	"bytes"
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// Flags are the flags by which a command line gives a program its data,
// in the manner of jq --arg: each binds a name to a value, which the
// program reads as it reads a definition of its own (Engine.Bind). They
// are how text from outside reaches a program — bound, never written into
// its source.
//
//	--arg name=text         the text, as a String
//	--json name=<json>      the JSON text, as the value FromJSON reads
//	--file name=path        the text of the file, as a String
//	--json-file name=path   the JSON text in the file, as a value
//
// A host with no flags of its own has Parse take them off its arguments.
// A host with a flag package registers them with it under the names it
// likes: Arg, JSON, File and JSONFile each give a flag in the form the
// standard library's flag package takes, and pflag. Either way the values
// wait in the Flags until Bind gives them to an engine, so the flags can
// be read before the engine is built.
//
//	flags := host.Flags{ReadFile: os.ReadFile}
//	args, err := flags.Parse(os.Args[1:])
//	…
//	err = flags.Bind(eng)
//
// The zero Flags is ready to use, and reads no file.
type Flags struct {
	// ReadFile reads the file a flag names, as os.ReadFile does, which is
	// what a command-line program gives. Nothing is read from the disk
	// unless the host says how: with none, Parse leaves --file and
	// --json-file where they are, as flags that are not its own, and the
	// flags File and JSONFile give refuse every value.
	ReadFile func(name string) ([]byte, error)

	bound []binding
}

// The kinds of flag: what the text after `name=` is.
const (
	flagArg      = "text"
	flagJSON     = "json"
	flagFile     = "path"
	flagJSONFile = "path of json"
)

// Flag is one of a command line's binding flags, in the form a flag
// package takes: it is a flag.Value of the standard library, and a
// pflag.Value. Each value it is set to is a binding, `name=…`, kept in
// the Flags it came from. A Flags makes one — Arg, JSON, File or JSONFile
// — and a Flag that came from none, the zero Flag, refuses every value.
type Flag struct {
	flags *Flags
	kind  string
}

// Arg is the flag that binds a name to text: set to `name=text`, it binds
// name to the String text, whatever the text holds.
func (f *Flags) Arg() *Flag { return &Flag{f, flagArg} }

// JSON is the flag that binds a name to a JSON value: set to
// `name=<json>`, it binds name to the value FromJSON reads the text as.
func (f *Flags) JSON() *Flag { return &Flag{f, flagJSON} }

// File is the flag that binds a name to a file's text: set to
// `name=path`, it binds name to a String, the bytes ReadFile reads.
func (f *Flags) File() *Flag { return &Flag{f, flagFile} }

// JSONFile is the flag that binds a name to the JSON value in a file: set
// to `name=path`, it binds name to the value FromJSON reads the file as.
func (f *Flags) JSONFile() *Flag { return &Flag{f, flagJSONFile} }

// String is the flag's default as a flag package shows it: none.
func (*Flag) String() string { return "" }

// Type names what the flag takes, as pflag shows it in a usage line.
func (f *Flag) Type() string {
	if f.kind == flagArg || f.kind == flagJSON {
		return "name=" + f.kind
	}
	return "name=path"
}

// Set takes one binding, `name=…`: it makes the value and keeps it under
// the name. The name is all that stands before the first `=`, and has to
// be one a word can have; what stands after is the flag's to read, and
// may hold anything, more `=` included.
//
// The error is a *core.BoruError: a `json_error` for text that is not
// JSON, placed in that text; the kernel's `invalid_word_name` for a name
// no word can have; and otherwise a `host_error`, which wraps the error
// of a file that could not be read. A ReadFile's error that is a boru
// error already is returned as it is.
func (f *Flag) Set(value string) error {
	if refusal := f.set(value); refusal != nil {
		return refusal
	}
	return nil
}

// set is Set, its error as the type it is.
func (f *Flag) set(value string) *core.BoruError {
	if f == nil || f.flags == nil {
		return hostError("this Flag came from no Flags, and binds nothing: Arg, JSON, File and JSONFile make one", nil)
	}
	name, text, found := strings.Cut(value, "=")
	if !found {
		return hostError(fmt.Sprintf("want %s, and %q has no `=`", f.Type(), value), nil)
	}
	if err := core.ValidateWordName(name); err != nil {
		return boruError(err)
	}
	v, refusal := f.value(text)
	if refusal != nil {
		return refusal
	}
	f.flags.bound = append(f.flags.bound, binding{name: name, value: v})
	return nil
}

// value is the value the flag makes of the text after `name=`.
func (f *Flag) value(text string) (core.Value, *core.BoruError) {
	if f.kind == flagArg {
		return core.NewString(text), nil
	}
	if f.kind == flagJSON {
		return jsonOf("", []byte(text))
	}
	if f.flags.ReadFile == nil {
		return core.Value{}, hostError("no file is read: the host gave its flags no ReadFile", nil)
	}
	data, err := f.flags.ReadFile(text)
	if err != nil {
		// A reader with rules of its own says why in its own words: a
		// boru error keeps its code.
		if refusal, ok := err.(*core.BoruError); ok {
			return core.Value{}, refusal
		}
		return core.Value{}, hostError(fmt.Sprintf("cannot read %s: %v", text, err), err)
	}
	if f.kind == flagFile {
		return core.NewString(string(data)), nil
	}
	return jsonOf(text, data)
}

// jsonOf reads text, the whole of a JSON text a flag was given, in the
// file named when it came from one. A refusal carries the text, so that
// its report shows the line it points at, and the file's name.
func jsonOf(file string, text []byte) (core.Value, *core.BoruError) {
	v, err := FromJSON(bytes.NewReader(text))
	if err != nil {
		// The error is FromJSON's own, just made, and so is this
		// function's to add to.
		refusal := boruError(err)
		refusal.File, refusal.FullSource = file, string(text)
		return core.Value{}, refusal
	}
	return v, nil
}

// Parse takes the binding flags out of args, a command line's arguments,
// and returns the others in the order they stand. A flag is written
// `--arg name=text` or `--arg=name=text`, wherever on the line: before
// the other arguments, between them or after. `--` ends the flags: it is
// dropped, and what follows it is returned as it stands.
//
// It reads --arg and --json, and --file and --json-file when the Flags
// have a ReadFile. Every other argument is another's, a flag or not, and
// is returned untouched; so a host with flags of its own under these
// names, or with flags that take a value, registers Arg, JSON, File and
// JSONFile with its flag package and leaves Parse alone.
//
// The error is the one Set gives, with the flag's name before its words.
func (f *Flags) Parse(args []string) ([]string, error) {
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			return append(rest, args[i+1:]...), nil
		}
		name, value, inline := strings.Cut(args[i], "=")
		flag := f.named(name)
		if flag == nil {
			rest = append(rest, args[i])
			continue
		}
		if !inline {
			if i++; i == len(args) {
				return nil, hostError(fmt.Sprintf("%s: want %s after it, and the arguments end", name, flag.Type()), nil)
			}
			value = args[i]
		}
		if refusal := flag.set(value); refusal != nil {
			// A copy that says which flag: the error may be one a
			// ReadFile keeps.
			under := *refusal
			under.Detail = name + ": " + refusal.Detail
			return nil, &under
		}
	}
	return rest, nil
}

// named is the flag Parse reads under name, nil when name is not one of
// its flags.
func (f *Flags) named(name string) *Flag {
	switch {
	case name == "--arg":
		return f.Arg()
	case name == "--json":
		return f.JSON()
	case name == "--file" && f.ReadFile != nil:
		return f.File()
	case name == "--json-file" && f.ReadFile != nil:
		return f.JSONFile()
	}
	return nil
}

// Bind binds each value the flags were given on e, in the order they were
// given, as Engine.Bind does: a name given twice has its last value. Its
// error is Engine.Bind's, for a name the engine has as a word of its own.
func (f *Flags) Bind(e *Engine) error {
	for _, b := range f.bound {
		if err := e.Bind(b.name, b.value); err != nil {
			return err
		}
	}
	return nil
}
