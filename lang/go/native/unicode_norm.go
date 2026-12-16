package native

import "golang.org/x/text/unicode/norm"

// NormalizeUnicode puts s in the Unicode normalisation form named form —
// "NFC", "NFD", "NFKC" or "NFKD" — with golang.org/x/text/unicode/norm, and
// answers any other name with s as it is. It is the normaliser the whole
// language gives boru:string-util (pure/go/modules.StringUtilWith): pure's
// module links no Unicode tables, and normalises only with one a host
// gives it.
func NormalizeUnicode(form, s string) string {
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
