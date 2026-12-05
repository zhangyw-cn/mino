// Package fulltext builds and serves the workspace full-text index.
package fulltext

import (
	"sort"
	"strings"
	"unicode"
)

// Token is one indexable term and where it sits in the source text.
type Token struct {
	Term  string
	Start int // rune offset, inclusive
	End   int // rune offset, exclusive
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// Scan splits text into terms. A run of Latin letters and digits is one
// lowercased term; a run of CJK characters is a single term when it has one
// character and every adjacent bigram otherwise.
func Scan(text string) []Token {
	runes := []rune(text)
	out := make([]Token, 0, len(runes)/2)
	for i := 0; i < len(runes); {
		if !isWordRune(runes[i]) {
			i++
			continue
		}
		cjk := isCJK(runes[i])
		j := i
		for j < len(runes) && isWordRune(runes[j]) && isCJK(runes[j]) == cjk {
			j++
		}
		chunk := runes[i:j]
		if cjk {
			if len(chunk) == 1 {
				out = append(out, Token{Term: string(chunk), Start: i, End: j})
			} else {
				for k := 0; k+1 < len(chunk); k++ {
					out = append(out, Token{Term: string(chunk[k : k+2]), Start: i + k, End: i + k + 2})
				}
			}
		} else {
			out = append(out, Token{Term: strings.ToLower(string(chunk)), Start: i, End: j})
		}
		i = j
	}
	return out
}

// Terms returns the distinct terms of text in lexicographic order.
func Terms(text string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 8)
	for _, tok := range Scan(text) {
		if _, ok := seen[tok.Term]; ok {
			continue
		}
		seen[tok.Term] = struct{}{}
		out = append(out, tok.Term)
	}
	sort.Strings(out)
	return out
}

// CountTerms returns how often each term occurs in text.
func CountTerms(text string) map[string]int32 {
	out := make(map[string]int32)
	for _, tok := range Scan(text) {
		out[tok.Term]++
	}
	return out
}

// termsInOrder is Terms without the sort: phrase groups must keep the order the
// caller wrote.
func termsInOrder(text string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 8)
	for _, tok := range Scan(text) {
		if _, ok := seen[tok.Term]; ok {
			continue
		}
		seen[tok.Term] = struct{}{}
		out = append(out, tok.Term)
	}
	return out
}

// Query splits a query into groups that must all appear on the same line.
// Every term of a group must appear consecutively, in order, in the line's
// token stream. A quoted span is one group; an unquoted word is one group.
func Query(q string) [][]string {
	groups := make([][]string, 0, 4)
	runes := []rune(q)
	for i := 0; i < len(runes); {
		if unicode.IsSpace(runes[i]) {
			i++
			continue
		}
		if runes[i] == '"' {
			j := i + 1
			for j < len(runes) && runes[j] != '"' {
				j++
			}
			if j >= len(runes) {
				// Unpaired quote: treat it as a separator and keep the rest.
				i++
				continue
			}
			if terms := termsInOrder(string(runes[i+1 : j])); len(terms) > 0 {
				groups = append(groups, terms)
			}
			i = j + 1
			continue
		}
		j := i
		for j < len(runes) && !unicode.IsSpace(runes[j]) && runes[j] != '"' {
			j++
		}
		if terms := termsInOrder(string(runes[i:j])); len(terms) > 0 {
			groups = append(groups, terms)
		}
		i = j
	}
	return groups
}
