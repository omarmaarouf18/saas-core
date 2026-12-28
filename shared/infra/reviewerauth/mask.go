package reviewerauth

import "strings"

// MaskPhone hides the middle of a phone number: the first three characters
// (the country code, e.g. "+20") and the last three digits stay readable, so
// a reviewer can still recognise it.
func MaskPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return ""
	}

	runes := []rune(phone)
	if len(runes) <= 6 {
		// Too short to keep a country code and a tail apart — mask it all.
		return strings.Repeat("•", len(runes))
	}

	return string(runes[:3]) + strings.Repeat("•", len(runes)-6) + string(runes[len(runes)-3:])
}
