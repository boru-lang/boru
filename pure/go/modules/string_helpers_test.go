package modules

import "strings"

// testNorm stands in for a host's Unicode normaliser, which pure links
// none of: it composes and decomposes é and É, and the compatibility forms
// fold the ﬁ ligature too. That tells each form apart, which is all the
// string words' tests ask of it; the whole language's normaliser
// (lang/go/native.NormalizeUnicode) is tested where it lives.
func testNorm(form, s string) string {
	compose := strings.NewReplacer("e\u0301", "\u00e9", "E\u0301", "\u00c9")
	decompose := strings.NewReplacer("\u00e9", "e\u0301", "\u00c9", "E\u0301")
	switch form {
	case "NFC":
		return compose.Replace(s)
	case "NFD":
		return decompose.Replace(s)
	case "NFKC":
		return compose.Replace(strings.ReplaceAll(s, "\ufb01", "fi"))
	case "NFKD":
		return decompose.Replace(strings.ReplaceAll(s, "\ufb01", "fi"))
	}
	return s
}

// testWords is the build of the string words over testNorm, as
// StringModuleNatives(testNorm) makes it.
func testWords() *stringWords {
	return &stringWords{norm: testNorm, keys: strOptKeys(), enums: strOptEnums()}
}
