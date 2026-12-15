package store

import (
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var titleTokens = map[string]bool{
	"dr": true, "dra": true, "mtro": true, "mtra": true, "mc": true, "mca": true,
	"ing": true, "lic": true, "phd": true, "jr": true, "sr": true, "prof": true,
	"profesor": true, "profesora": true, "c": true, "m": true,
}

func stripAccents(s string) string {
	t := norm.NFD.String(s)
	var b strings.Builder
	for _, r := range t {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func NameTokens(name string) []string {
	clean := stripAccents(strings.ToLower(name))
	clean = strings.NewReplacer(".", " ", ",", " ", "-", " ", "_", " ", "/", " ").Replace(clean)
	fields := strings.Fields(clean)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if f == "" || titleTokens[f] {
			continue
		}
		out = append(out, f)
	}
	return out
}

func NormalizeName(name string) string {
	tokens := NameTokens(name)
	sort.Strings(tokens)
	return strings.Join(tokens, " ")
}

func TokenSimilarity(a, b string) float64 {
	ta := map[string]bool{}
	tb := map[string]bool{}
	for _, t := range NameTokens(a) {
		ta[t] = true
	}
	for _, t := range NameTokens(b) {
		tb[t] = true
	}
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for t := range ta {
		if tb[t] {
			inter++
		}
	}
	union := len(ta) + len(tb) - inter
	return float64(inter) / float64(union)
}

func Slugify(name string) string {
	s := stripAccents(strings.ToLower(name))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "profesor"
	}
	return out
}

func NormalizeSubject(s string) string {
	clean := stripAccents(strings.ToLower(s))
	var b strings.Builder
	lastSpace := true
	for _, r := range clean {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}
