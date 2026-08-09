package core

import "unicode/utf8"

// Stream helpers preserve UTF-8 boundaries across fixed-size reads.

// CompleteRuneLen returns the byte length of b's longest complete UTF-8 prefix.
func CompleteRuneLen(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	// Find the start byte of the final rune.
	i := len(b) - 1
	for i >= 0 && !utf8.RuneStart(b[i]) {
		i--
	}
	if i < 0 {
		return len(b) // all continuation bytes; nothing sensible to hold back
	}
	if size := runeByteLen(b[i]); size > 1 && len(b)-i < size {
		return i // final rune is incomplete — hold it back
	}
	return len(b)
}

// SplitUTF8 splits s near limit without cutting a UTF-8 rune.
// The head may exceed limit when the first rune is larger than limit.
func SplitUTF8(s string, limit int) (head, tail string) {
	if limit < 0 {
		limit = 0
	}
	if limit >= len(s) {
		return s, ""
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	if cut == 0 && limit > 0 {
		_, size := utf8.DecodeRuneInString(s)
		cut = size
	}
	return s[:cut], s[cut:]
}

// runeByteLen reports how many bytes the UTF-8 rune beginning with lead occupies.
func runeByteLen(lead byte) int {
	switch {
	case lead < 0xC0:
		return 1
	case lead < 0xE0:
		return 2
	case lead < 0xF0:
		return 3
	default:
		return 4
	}
}
