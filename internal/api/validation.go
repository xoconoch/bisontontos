package api

import (
	"net/mail"
	"net/url"
	"strings"
)

func validEmail(raw string) bool {
	if raw == "" || len([]rune(raw)) > 120 {
		return false
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil {
		return false
	}
	return addr.Name == "" && strings.EqualFold(addr.Address, raw)
}

func sanitizeSourceURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	return u.String()
}
