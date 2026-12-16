// Package normalize puts text in a Unicode normalisation form, with the
// tables of golang.org/x/text/unicode/norm. It is the normaliser a host
// gives boru:string-util (pure/go/modules.StringUtilWith): pure links no
// Unicode tables of its own, so a host that offers normalisation links
// this package, and one that does not links nothing for it.
//
//	str := modules.StringUtilWith(normalize.Unicode)
//
// The package keeps no state and builds nothing at initialisation.
package normalize

import "golang.org/x/text/unicode/norm"

// Unicode puts s in the Unicode normalisation form named form — "NFC",
// "NFD", "NFKC" or "NFKD" — and answers any other name with s as it is.
// It is a pure/go/modules.Normalizer.
func Unicode(form, s string) string {
	switch form {
	case "NFC":
		return norm.NFC.String(s)
	case "NFD":
		return norm.NFD.String(s)
	case "NFKC":
		return norm.NFKC.String(s)
	case "NFKD":
		return norm.NFKD.String(s)
	default:
		return s
	}
}
