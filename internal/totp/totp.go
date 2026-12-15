package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	Period = 30
	Digits = 6
)

// NormalizeSecret strips spaces, dashes and padding and uppercases a base32
// TOTP secret.
func NormalizeSecret(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	s = strings.TrimRight(s, "=")
	return s
}

func DecodeSecret(raw string) ([]byte, error) {
	norm := NormalizeSecret(raw)
	if norm == "" {
		return nil, errors.New("secreto TOTP vacío")
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(norm)
	if err != nil {
		return nil, errors.New("secreto TOTP inválido (debe ser base32)")
	}
	if len(key) < 20 {
		return nil, errors.New("secreto TOTP demasiado corto (mínimo 160 bits)")
	}
	return key, nil
}

func ValidateSecret(raw string) error {
	_, err := DecodeSecret(raw)
	return err
}

func GenerateSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

func stepAt(t time.Time) int64 {
	return t.Unix() / Period
}

func CodeForStep(key []byte, step int64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (int(sum[offset])&0x7f)<<24 |
		(int(sum[offset+1])&0xff)<<16 |
		(int(sum[offset+2])&0xff)<<8 |
		(int(sum[offset+3]) & 0xff)
	return fmt.Sprintf("%06d", value%1000000)
}

// ValidateCode verifies code against secret at time t allowing ±1 step of
// clock skew and returns the matched step so callers can enforce one-time use.
func ValidateCode(secret, code string, t time.Time) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != Digits {
		return 0, false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return 0, false
		}
	}
	key, err := DecodeSecret(secret)
	if err != nil {
		return 0, false
	}
	current := stepAt(t)
	for _, delta := range []int64{0, -1, 1} {
		step := current + delta
		expected := CodeForStep(key, step)
		if hmac.Equal([]byte(expected), []byte(code)) {
			return step, true
		}
	}
	return 0, false
}

func URI(issuer, account, secret string) string {
	if issuer == "" {
		issuer = "Bisontontos"
	}
	if account == "" {
		account = "admin"
	}
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", NormalizeSecret(secret))
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}
