package geo

import (
	"context"
	"strings"
	"unicode"
)

// Keys of the standard Arabic (101) layout by the Latin character on the same
// key. The b key types two letters (lam-alef).
var arabicByLatinKey = map[rune]string{
	'q': "ض", 'w': "ص", 'e': "ث", 'r': "ق", 't': "ف", 'y': "غ", 'u': "ع", 'i': "ه", 'o': "خ", 'p': "ح", '[': "ج", ']': "د",
	'a': "ش", 's': "س", 'd': "ي", 'f': "ب", 'g': "ل", 'h': "ا", 'j': "ت", 'k': "ن", 'l': "م", ';': "ك", '\'': "ط",
	'z': "ئ", 'x': "ء", 'c': "ؤ", 'v': "ر", 'b': "لا", 'n': "ى", 'm': "ة", ',': "و", '.': "ز", '/': "ظ", '`': "ذ",
}

var latinByArabicKey = func() map[rune]rune {
	m := make(map[rune]rune, len(arabicByLatinKey))
	for latin, arabic := range arabicByLatinKey {
		if r := []rune(arabic); len(r) == 1 {
			m[r[0]] = latin
		}
	}
	return m
}()

// Words that start Egyptian addresses and carry no "al-" prefix, which
// looksLikeMistypedArabic recognizes by itself.
var commonArabicAddressWords = map[string]bool{
	"شارع": true, "ميدان": true, "مدينة": true, "جامعة": true, "مستشفى": true, "كوبري": true, "مسجد": true,
	"كنيسة": true, "مدرسة": true, "كلية": true, "محطة": true, "مطار": true, "نادي": true, "طريق": true,
	"عمارة": true, "برج": true, "سوق": true, "قرية": true, "مركز": true, "مول": true, "صيدلية": true,
	"مطعم": true, "كافيه": true, "بنك": true, "مصر": true, "حدائق": true, "مساكن": true, "كفر": true,
	"طنطا": true, "بنها": true, "دمياط": true, "بورسعيد": true, "اسيوط": true, "سوهاج": true, "قنا": true,
	"اسوان": true, "دمنهور": true, "طلخا": true, "حلوان": true, "شبرا": true,
}

// arabicFromLatinKeys returns what the same keys type on the Arabic layout.
func arabicFromLatinKeys(q string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(q) {
		if arabic, ok := arabicByLatinKey[r]; ok {
			b.WriteString(arabic)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// latinFromArabicKeys returns what the same keys type on the English layout.
func latinFromArabicKeys(q string) string {
	var b strings.Builder
	for _, r := range strings.ReplaceAll(q, "لا", "b") {
		if latin, ok := latinByArabicKey[r]; ok {
			b.WriteRune(latin)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// looksLikeMistypedArabic reports whether Latin text is almost certainly
// Arabic typed with the keyboard left on English. It only accepts signs that
// real Latin addresses do not have.
func looksLikeMistypedArabic(q string) bool {
	for _, word := range strings.Fields(strings.ToLower(q)) {
		if strings.HasPrefix(word, "hg") || strings.ContainsAny(word, "[];`") || commonArabicAddressWords[arabicFromLatinKeys(word)] {
			return true
		}
		letters := strings.IndexFunc(word, func(r rune) bool { return r < 'a' || r > 'z' }) < 0
		if letters && len(word) >= 5 && !strings.ContainsAny(word, "aeiouy") {
			return true
		}
	}
	return false
}

// autocompleteQueries returns the texts to search for q, in order: the second
// one only matters when the first finds nothing.
func autocompleteQueries(q string) []string {
	var hasArabic, hasLatin bool
	for _, r := range q {
		hasArabic = hasArabic || unicode.Is(unicode.Arabic, r)
		hasLatin = hasLatin || unicode.Is(unicode.Latin, r)
	}
	switch {
	case hasLatin && !hasArabic:
		arabic := arabicFromLatinKeys(q)
		if looksLikeMistypedArabic(q) {
			return []string{arabic, q}
		}
		return []string{q, arabic}
	case hasArabic && !hasLatin:
		if latin := latinFromArabicKeys(q); strings.ContainsAny(latin, "aeiou") {
			return []string{q, latin}
		}
	}
	return []string{q}
}

// AutocompleteAnyLayout is Autocomplete for text that may have been typed with
// the keyboard on the wrong language. It makes one Google request, and a second
// one only when the first finds nothing.
func (c *Client) AutocompleteAnyLayout(ctx context.Context, query, session, lang string) ([]Suggestion, error) {
	var out []Suggestion
	for i, q := range autocompleteQueries(query) {
		found, err := c.Autocomplete(ctx, q, session, lang)
		if err != nil {
			if i > 0 {
				// The search itself worked and found nothing.
				return out, nil
			}
			return nil, err
		}
		if len(found) > 0 {
			return found, nil
		}
		out = found
	}
	return out, nil
}
