package domain

import "regexp"

// Go's regexp (RE2) has no lookbehind, so "whole word" checks are done by
// finding candidate matches and then checking the characters on either side.

func isASCIILetter(b byte) bool { return (b|0x20) >= 'a' && (b|0x20) <= 'z' }

func isASCIIAlnum(b byte) bool { return isASCIILetter(b) || (b >= '0' && b <= '9') }

// countBounded counts matches of re in s whose neighbors are not "inside a
// word" according to inWord.
func countBounded(re *regexp.Regexp, s string, inWord func(byte) bool) int {
	n := 0
	for _, loc := range re.FindAllStringIndex(s, -1) {
		start, end := loc[0], loc[1]
		if start > 0 && inWord(s[start-1]) {
			continue
		}
		if end < len(s) && inWord(s[end]) {
			continue
		}
		n++
	}
	return n
}

// containsBounded reports whether re matches s as a whole word.
//
// FindAllStringIndex returns non-overlapping leftmost matches, so a rejected
// candidate can hide a valid one starting inside it; scanning from every
// offset avoids that.
func containsBounded(re *regexp.Regexp, s string, inWord func(byte) bool) bool {
	for offset := 0; offset < len(s); {
		loc := re.FindStringIndex(s[offset:])
		if loc == nil {
			return false
		}
		start, end := offset+loc[0], offset+loc[1]
		if (start == 0 || !inWord(s[start-1])) && (end == len(s) || !inWord(s[end])) {
			return true
		}
		offset = start + 1
	}
	return false
}
