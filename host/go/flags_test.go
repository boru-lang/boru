package host_test

import (
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// files is a ReadFile over the files given, name then text; any other
// name is a file that does not exist.
func files(entries ...string) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		for i := 0; i < len(entries); i += 2 {
			if entries[i] == name {
				return []byte(entries[i+1]), nil
			}
		}
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
}

// bound is what the names given are bound to on a fresh engine once flags
// has bound its values on it.
func bound(t *testing.T, flags *host.Flags, names string) string {
	t.Helper()
	e := engine(t, host.Options{})
	must(t, flags.Bind(e))
	return eval(t, e, names)
}

func TestFlagsParse(t *testing.T) {
	for _, tc := range []struct {
		name  string
		args  []string
		rest  []string
		names string // the names to read back
		want  string // what they are bound to
	}{
		{"no arguments", nil, []string{}, "", ""},
		{"none of the flags", []string{"run", "-v", "--out", "x"}, []string{"run", "-v", "--out", "x"}, "", ""},
		{"text", []string{"--arg", "who=world"}, []string{}, "who", "'world'"},
		{"text, in one argument", []string{"--arg=who=world"}, []string{}, "who", "'world'"},
		{"text is text, whatever it holds", []string{"--arg", `who=1 add 2 "] print`, "--arg", "n=42", "--arg", "j={}"}, []string{}, "who n j", `'1 add 2 "] print' '42' '{}'`},
		{"empty text", []string{"--arg", "who="}, []string{}, "who", "''"},
		{"text with = in it", []string{"--arg", "expr=a=b=c", "--arg=q=x=y"}, []string{}, "expr q", "'a=b=c' 'x=y'"},
		{"text that looks like a flag", []string{"--arg", "f=--json"}, []string{}, "f", "'--json'"},
		{"JSON", []string{"--json", `cfg={"name":"n","ids":[1,2],"on":true,"none":null}`}, []string{}, "cfg", "{name:'n' ids:[1 2] on:true none:none}"},
		{"JSON, in one argument", []string{`--json=n=12345678901234567890`}, []string{}, "n", "0d12345678901234567890"},
		{"a JSON string", []string{"--json", `s="a\nb"`}, []string{}, "s", `'a\nb'`},
		{"a file's text", []string{"--file", "body=note.txt"}, []string{}, "body", `'line one\nline two\n'`},
		{"a file's text is text", []string{"--file=body=data.json"}, []string{}, "body", `'{"k": [1, 2]}'`},
		{"a file's JSON", []string{"--json-file", "data=data.json"}, []string{}, "data", "{k:[1 2]}"},
		{"a file's JSON, in one argument", []string{"--json-file=data=data.json"}, []string{}, "data", "{k:[1 2]}"},
		{"a path with = in it", []string{"--file", "body=a=b.txt"}, []string{}, "body", "'named with ='"},
		{"among the other arguments", []string{"run", "--arg", "a=1", "-v", "prog", "--json", "b=2", "tail"}, []string{"run", "-v", "prog", "tail"}, "a b", "'1' 2"},
		{"the last of a name is its value", []string{"--arg", "a=first", "--json", "a=2", "--arg", "a=last"}, []string{}, "a", "'last'"},
		{"-- ends the flags", []string{"--arg", "a=1", "--", "--arg", "b=2", "--", "x"}, []string{"--arg", "b=2", "--", "x"}, "a", "'1'"},
		{"-- first", []string{"--", "--json", "b=2"}, []string{"--json", "b=2"}, "", ""},
		{"-- last", []string{"x", "--"}, []string{"x"}, "", ""},
		{"a flag that only starts like one", []string{"--args", "a=1", "--argument=a=1", "-arg", "a=1", "--jsonl", "arg", "--arg-file"}, []string{"--args", "a=1", "--argument=a=1", "-arg", "a=1", "--jsonl", "arg", "--arg-file"}, "", ""},
	} {
		flags := host.Flags{ReadFile: files("note.txt", "line one\nline two\n", "data.json", `{"k": [1, 2]}`, "a=b.txt", "named with =")}
		rest, err := flags.Parse(tc.args)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !reflect.DeepEqual(rest, tc.rest) {
			t.Errorf("%s: the other arguments are %q, want %q", tc.name, rest, tc.rest)
		}
		if got := bound(t, &flags, tc.names); got != tc.want {
			t.Errorf("%s: %s is bound to %s, want %s", tc.name, tc.names, got, tc.want)
		}
	}
}

// The arguments given are not changed, and what is returned is the
// caller's to change.
func TestFlagsParseLeavesItsArgumentsAlone(t *testing.T) {
	args := []string{"a", "--arg", "x=1", "--", "b", "c"}
	saved := append([]string{}, args...)
	var flags host.Flags
	rest, err := flags.Parse(args)
	must(t, err)
	rest = append(rest[:1], "changed")
	if !reflect.DeepEqual(args, saved) || !reflect.DeepEqual(rest, []string{"a", "changed"}) {
		t.Errorf("the arguments are now %q, and what was returned %q", args, rest)
	}
}

// Without a ReadFile no file is read: the file flags are not Parse's, and
// stay where they are.
func TestFlagsReadNoFileUnlessTold(t *testing.T) {
	var flags host.Flags
	args := []string{"--file", "body=/etc/passwd", "--json-file=data=/etc/passwd", "--arg", "a=1"}
	rest, err := flags.Parse(args)
	must(t, err)
	if want := []string{"--file", "body=/etc/passwd", "--json-file=data=/etc/passwd"}; !reflect.DeepEqual(rest, want) {
		t.Errorf("the other arguments are %q, want %q", rest, want)
	}
	// Registered with a flag package all the same, they refuse.
	for _, f := range []*host.Flag{flags.File(), flags.JSONFile()} {
		err := f.Set("body=/etc/passwd")
		if err == nil {
			t.Fatal("a file flag read a file with no ReadFile")
		}
		if be := coded(t, err); be.Code != "host_error" || be.Detail != "no file is read: the host gave its flags no ReadFile" {
			t.Errorf("%s: %s", be.Code, be.Detail)
		}
	}
	if got := bound(t, &flags, "a"); got != "'1'" {
		t.Errorf("a is bound to %s", got)
	}
}

// A Flag is one a Flags made. The zero Flag, and a nil one, came from
// none: each refuses every value, where it would otherwise have no Flags
// to keep the value in.
func TestFlagFromNoFlagsRefuses(t *testing.T) {
	var none *host.Flag
	for _, f := range []*host.Flag{{}, none} {
		err := f.Set("a=1")
		if err == nil {
			t.Fatal("a Flag that came from no Flags took a value")
		}
		if be := coded(t, err); be.Code != "host_error" || be.Detail != "this Flag came from no Flags, and binds nothing: Arg, JSON, File and JSONFile make one" {
			t.Errorf("%s: %s", be.Code, be.Detail)
		}
		if got := f.String(); got != "" {
			t.Errorf("its default is %q", got)
		}
	}
}

func TestFlagsParseRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		code   string
		detail string
	}{
		{"no value", []string{"x", "--arg"}, "host_error", "--arg: want name=text after it, and the arguments end"},
		{"no value for JSON", []string{"--json"}, "host_error", "--json: want name=json after it, and the arguments end"},
		{"no value for a file", []string{"--file"}, "host_error", "--file: want name=path after it, and the arguments end"},
		{"no value for a file of JSON", []string{"--json-file"}, "host_error", "--json-file: want name=path after it, and the arguments end"},
		{"no =", []string{"--arg", "who"}, "host_error", "--arg: want name=text, and \"who\" has no `=`"},
		{"no = and the next flag", []string{"--arg", "--json", "a=1"}, "host_error", "--arg: want name=text, and \"--json\" has no `=`"},
		{"no name", []string{"--arg", "=x"}, "invalid_word_name", "--arg: word name cannot be empty"},
		{"nothing at all", []string{"--arg="}, "host_error", "--arg: want name=text, and \"\" has no `=`"},
		{"a type's name", []string{"--json", "Cfg={}"}, "invalid_word_name", `--json: word "Cfg" must begin with [a-z_-$]; got "C"`},
		{"a name with a space", []string{"--arg=my name=x"}, "invalid_word_name", `--arg: word "my name" contains illegal character " " at position 2 (allowed: [a-z0-9_-$] after the first letter)`},
		{"text that is not JSON", []string{"--json", "cfg={a:1}"}, "json_error", "--json: `a` where a map's key should be, a string in double quotes"},
		{"no JSON", []string{"--json", "cfg="}, "json_error", "--json: there is no JSON text: the input is empty"},
		{"two JSON texts", []string{"--json", "cfg=1 2"}, "json_error", "--json: `2` after the end of the text, which is one value"},
		{"a file that is not there", []string{"--file", "body=nosuch.txt"}, "host_error", "--file: cannot read nosuch.txt: open nosuch.txt: file does not exist"},
		{"a JSON file that is not there", []string{"--json-file", "data=nosuch.json"}, "host_error", "--json-file: cannot read nosuch.json: open nosuch.json: file does not exist"},
		{"a file that is not JSON", []string{"--json-file", "data=bad.json"}, "json_error", "--json-file: `]` where a value should be"},
	} {
		flags := host.Flags{ReadFile: files("bad.json", "{\n  \"k\": [1, ]\n}\n")}
		rest, err := flags.Parse(tc.args)
		if err == nil {
			t.Errorf("%s: no error; the other arguments are %q", tc.name, rest)
			continue
		}
		if be := coded(t, err); be.Code != tc.code || be.Detail != tc.detail {
			t.Errorf("%s:\n got %s: %s\nwant %s: %s", tc.name, be.Code, be.Detail, tc.code, tc.detail)
		}
		if rest != nil {
			t.Errorf("%s: arguments returned with the error: %q", tc.name, rest)
		}
	}
}

// A refusal of JSON says where in the text it is, and carries the text,
// so its report shows the line; in a file, it names the file. The error
// of a file that could not be read is the file system's, wrapped.
func TestFlagsErrorsSayWhere(t *testing.T) {
	flags := host.Flags{ReadFile: files("bad.json", "{\n  \"k\": [1, ]\n}\n")}
	_, err := flags.Parse([]string{"--json-file", "data=bad.json"})
	var report strings.Builder
	if status := host.Report(&report, err); status != 1 {
		t.Errorf("status %d", status)
	}
	if got, want := report.String(), "error: [boru/json_error]: --json-file: `]` where a value should be\n  --> bad.json:2:12\n  1 | {\n  2 |   \"k\": [1, ]\n                 ^ "; !strings.HasPrefix(got, want) {
		t.Errorf("the report is\n%s\nwant it to start\n%s", got, want)
	}

	_, err = flags.Parse([]string{"--json", `cfg={"a": tru}`})
	report.Reset()
	host.Report(&report, err)
	if got, want := report.String(), "error: [boru/json_error]: --json: a word that is not a value: the one that starts with `t` is true\n  --> 1:7\n  1 | {\"a\": tru}\n            ^ "; !strings.HasPrefix(got, want) {
		t.Errorf("the report is\n%s\nwant it to start\n%s", got, want)
	}

	_, err = flags.Parse([]string{"--file", "body=nosuch.txt"})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the error of a file that is not there does not wrap the file system's: %v", err)
	}
}

// A ReadFile with rules of its own refuses in its own words: an error
// that is a boru error keeps its code, under Parse and under a flag
// package alike, and is not changed.
func TestFlagsKeepAReadersOwnRefusal(t *testing.T) {
	denied := &core.BoruError{Code: "permission_denied", Detail: "reading /etc/passwd is not allowed"}
	flags := host.Flags{ReadFile: func(string) ([]byte, error) { return nil, denied }}
	for _, name := range []string{"--file", "--json-file"} {
		_, err := flags.Parse([]string{name, "body=/etc/passwd"})
		if err == nil {
			t.Fatalf("%s: no error", name)
		}
		if be := coded(t, err); be.Code != "permission_denied" || be.Detail != name+": reading /etc/passwd is not allowed" {
			t.Errorf("%s: %s: %s", name, be.Code, be.Detail)
		}
	}
	for _, f := range []*host.Flag{flags.File(), flags.JSONFile()} {
		if err := f.Set("body=/etc/passwd"); err != denied {
			t.Errorf("a flag's error is %v, want the reader's own", err)
		}
	}
	if denied.Detail != "reading /etc/passwd is not allowed" {
		t.Errorf("the reader's error was changed: %s", denied.Detail)
	}
}

// The flags are a flag package's to parse: each is a flag.Value, under
// whatever name the host gives it.
func TestFlagsWithTheFlagPackage(t *testing.T) {
	dir := t.TempDir()
	note, data := filepath.Join(dir, "note.txt"), filepath.Join(dir, "data.json")
	must(t, os.WriteFile(note, []byte("a note\n"), 0o600))
	must(t, os.WriteFile(data, []byte(`{"k":[1,2]}`), 0o600))

	flags := host.Flags{ReadFile: os.ReadFile}
	set := flag.NewFlagSet("tool", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	verbose := set.Bool("v", false, "say more")
	set.Var(flags.Arg(), "arg", "bind `name=text`")
	set.Var(flags.JSON(), "argjson", "bind `name=json`")
	set.Var(flags.File(), "rawfile", "bind `name=path`, the file's text")
	set.Var(flags.JSONFile(), "slurpfile", "bind `name=path`, the file's JSON")
	must(t, set.Parse([]string{"-v", "-arg", "who=world", "--argjson", "n=[1,2.5]", "-rawfile", "note=" + note, "--slurpfile=data=" + data, "-arg=who=again", "program"}))
	if !*verbose || !reflect.DeepEqual(set.Args(), []string{"program"}) {
		t.Errorf("verbose %v, arguments %q", *verbose, set.Args())
	}
	if got, want := bound(t, &flags, "who n note data"), `'again' [1 2.5] 'a note\n' {k:[1 2]}`; got != want {
		t.Errorf("bound %s, want %s", got, want)
	}

	// The package reports a refusal under the flag's own name.
	err := set.Parse([]string{"--argjson", "n=[1,"})
	if err == nil || !strings.HasPrefix(err.Error(), `invalid value "n=[1," for flag -argjson: `) || !strings.Contains(err.Error(), "the text ends where a value should be") {
		t.Errorf("the flag package's error: %v", err)
	}
	// And shows each flag with no default, and with what it takes.
	var usage strings.Builder
	set.SetOutput(&usage)
	set.PrintDefaults()
	if got := usage.String(); strings.Contains(got, "default") || !strings.Contains(got, "-argjson name=json") {
		t.Errorf("the usage is\n%s", got)
	}
	for f, want := range map[*host.Flag]string{flags.Arg(): "name=text", flags.JSON(): "name=json", flags.File(): "name=path", flags.JSONFile(): "name=path"} {
		if got := f.Type(); got != want || f.String() != "" {
			t.Errorf("a flag's type is %q, want %q; its default %q", got, want, f.String())
		}
	}
	// A flag package asks a flag it made itself for its default.
	var none *host.Flag
	if none.String() != "" {
		t.Error("a nil flag has a default")
	}
}

// Bind gives the engine the values in the order they were given, and
// stops at a name the engine will not bind.
func TestFlagsBind(t *testing.T) {
	var flags host.Flags
	_, err := flags.Parse([]string{"--arg", "first=1", "--arg", "add=2", "--arg", "last=3"})
	must(t, err)
	e := engine(t, host.Options{})
	err = flags.Bind(e)
	if err == nil {
		t.Fatal("a built-in word was bound")
	}
	if be := coded(t, err); be.Code != "reserved_word" || be.Detail != "bind add: 'add' is a built-in word and cannot be redefined" {
		t.Errorf("%s: %s", be.Code, be.Detail)
	}
	if got := eval(t, e, "first"); got != "'1'" {
		t.Errorf("first is bound to %s", got)
	}
	if be := fails(t, e, "last"); be.Code != "undefined_word" {
		t.Errorf("last: %s", be.Code)
	}

	// The same flags bind on any number of engines, and bind nothing when
	// none was given.
	var again host.Flags
	_, err = again.Parse([]string{"--json", `x={"a":1}`})
	must(t, err)
	for range 2 {
		if got := bound(t, &again, "x.a"); got != "1" {
			t.Errorf("x.a is %s", got)
		}
	}
	var empty host.Flags
	must(t, empty.Bind(engine(t, host.Options{})))
}

// What a flag binds is data, not source: text that would be a program is
// a String, on an engine that checks, and the program reads it as one.
func TestFlagsBindDataNotSource(t *testing.T) {
	var flags host.Flags
	_, err := flags.Parse([]string{"--arg", `name=" ] print "gotcha`, "--json", `rows=[{"n":1},{"n":2}]`})
	must(t, err)
	e := engine(t, host.Options{Check: true})
	must(t, flags.Bind(e))
	if got := eval(t, e, `name is String  rows.1.n add 1`); got != "true 3" {
		t.Errorf("the program gave %s", got)
	}
}
