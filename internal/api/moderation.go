package api

import (
	"regexp"
	"strings"
)

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	urlRe   = regexp.MustCompile(`(?i)(https?://|www\.)`)
	phoneRe = regexp.MustCompile(`(?:\+?52)?[\s\-.]?(?:\d[\s\-.]?){10}`)
	spaceRe = regexp.MustCompile(`\s+`)
)

var blockedWords = []string{
	"pendejo", "pendeja", "puto", "puta", "cabron", "cabrona", "verga", "chinga",
	"mierda", "culero", "culera", "joto", "maricon", "idiota", "imbecil", "estupido",
	"estupida", "ratero", "ratera", "corrupto", "corrupta", "acoso", "violador",
}

func cleanText(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
}

func moderateComment(text string) string {
	low := strings.ToLower(text)
	if emailRe.MatchString(text) {
		return "no incluyas correos ni datos personales en la reseña"
	}
	if urlRe.MatchString(text) {
		return "no incluyas enlaces en la reseña"
	}
	if phoneRe.MatchString(text) {
		return "no incluyas numeros telefonicos en la reseña"
	}
	words := strings.FieldsFunc(low, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r == 'á' || r == 'é' || r == 'í' || r == 'ó' || r == 'ú' || r == 'ñ')
	})
	set := map[string]bool{}
	for _, w := range words {
		set[w] = true
	}
	for _, bad := range blockedWords {
		if set[bad] {
			return "la reseña contiene lenguaje ofensivo, modifícala antes de enviarla"
		}
	}
	return ""
}

func cleanTags(tags []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" || len(t) > 30 {
			continue
		}
		k := strings.ToLower(t)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, t)
		if len(out) >= 8 {
			break
		}
	}
	return out
}
