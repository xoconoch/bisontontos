package totp

import (
	"strings"
	"testing"
	"time"
)

func TestRFC6238Vector(t *testing.T) {
	// RFC 6238 SHA1 test secret "12345678901234567890" (base32).
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	key, err := DecodeSecret(secret)
	if err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	// At T=59s the RFC 8-digit value is 94287082; last 6 digits are 287082.
	if got := CodeForStep(key, 59/30); got != "287082" {
		t.Fatalf("code = %s, want 287082", got)
	}
	ts := time.Unix(59, 0)
	step, ok := ValidateCode(secret, "287082", ts)
	if !ok || step != 1 {
		t.Fatalf("ValidateCode = (%d,%v), want (1,true)", step, ok)
	}
}

func TestValidateCodeWindowAndFormat(t *testing.T) {
	secret, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateSecret(secret); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	code := CodeForStep(mustKey(t, secret), stepAt(now))
	if _, ok := ValidateCode(secret, code, now); !ok {
		t.Fatal("expected current code to validate")
	}
	prev := CodeForStep(mustKey(t, secret), stepAt(now)-1)
	if _, ok := ValidateCode(secret, prev, now); !ok {
		t.Fatal("expected previous step code to validate")
	}
	for _, bad := range []string{"", "12345", "abcdef", "1234567"} {
		if _, ok := ValidateCode(secret, bad, now); ok {
			t.Fatalf("expected %q to fail", bad)
		}
	}
}

func TestSecretValidationAndURI(t *testing.T) {
	if err := ValidateSecret("not-base32!!!"); err == nil {
		t.Fatal("expected invalid secret error")
	}
	if err := ValidateSecret("ABCDEF"); err == nil {
		t.Fatal("expected short secret error")
	}
	uri := URI("Bisontontos", "admin", "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ")
	if !strings.HasPrefix(uri, "otpauth://totp/Bisontontos:admin?") || !strings.Contains(uri, "secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ") {
		t.Fatalf("unexpected uri: %s", uri)
	}
}

func mustKey(t *testing.T, secret string) []byte {
	t.Helper()
	k, err := DecodeSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	return k
}
