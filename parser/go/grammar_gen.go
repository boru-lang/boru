// Code generated from grammar.json by TestDeclGrammarLiteral; DO NOT EDIT.

package parser

// declGrammarData is grammar.json, compiled: a parser build applies it
// without decoding the file (loadDeclGrammar). After a change to
// grammar.json, regenerate it:
//
//	BORU_UPDATE_GOLDEN=1 go test -run TestDeclGrammarLiteral ./parser/go
var declGrammarData = declGrammar{
	Schema: 1,
	Tokens: []declToken{
		{Name: "OP", Text: "("},
		{Name: "CP", Text: ")"},
		{Name: "DT", Text: "."},
		{Name: "SC", Text: ";"},
		{Name: "QM", Text: "?"},
		{Name: "BG", Text: "!"},
		{Name: "PI", Text: "|"},
		{Name: "AR", Text: "=>"},
		{Name: "BT", Text: "`"},
		{Name: "IS", Text: "${"},
		{Name: "TL"},
		{Name: "LA", Text: "<"},
		{Name: "RA", Text: ">"},
		{Name: "ML"},
		{Name: "XML"},
	},
	Edits: []declEdit{
		{Rule: "val", Op: "prependOpen", Alts: []declAlt{
			{S: [][]string{{"ML"}}, A: "minilangNode"},
			{S: [][]string{{"OP"}}, P: "paren"},
			{S: [][]string{{"LA"}}, P: "xml"},
			{S: [][]string{{"BT"}}, P: "interp"},
			{S: [][]string{{"CP"}}, Text: &declText[0]},
			{S: [][]string{{"SC"}}, Text: &declText[1]},
			{S: [][]string{{"QM"}}, Text: &declText[2]},
			{S: [][]string{{"BG"}}, Text: &declText[3]},
			{S: [][]string{{"PI"}}, Text: &declText[4]},
			{S: [][]string{{"AR"}}, A: "arrowTag"},
			{S: [][]string{{"DT"}}, Text: &declText[5]},
		}},
		{Rule: "val", Op: "prependClose", Alts: []declAlt{
			{S: [][]string{{"DT"}}, P: "dotchain", B: 1, C: "inPairValue"},
			{S: [][]string{{"BG"}, {"DT"}}, P: "dotchain", B: 2, C: "inPairValue"},
		}},
	},
}

// declText holds the alternates' text markers, which the literal
// addresses.
var declText = [...]string{")", ";", "?", "!", "|", "."}
