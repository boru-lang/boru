package format_test

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	format "github.com/boru-lang/boru/pure/format/go"
)

// A host reads a document's text itself and hands it to a format by name;
// what it gets back is boru values, which any writer turns into text. The
// tabnas readers (toml here) only read: a writer is one of EmitKinds.
func Example() {
	formats := format.DefaultFormats()
	vals, err := formats["toml"].Decode("[server]\nhost = \"example.org\"\nports = [80, 443]\n")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(vals))

	for _, k := range format.EmitKinds() {
		if k.Name == "json" {
			out, err := k.Encode(vals[0], map[string]any{"pretty": true})
			if err != nil {
				fmt.Println(err)
				return
			}
			fmt.Println(out)
		}
	}

	_, err = formats["toml"].Encode(vals[0])
	fmt.Println(format.IsReadOnlyFormatErr(err))
	// Output:
	// {server:{host:'example.org' ports:[80 443]}}
	// {
	//   "server": {
	//     "host": "example.org",
	//     "ports": [
	//       80,
	//       443
	//     ]
	//   }
	// }
	// true
}
