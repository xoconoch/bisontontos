package importer

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.169.254", "100.64.0.1", "0.0.0.0", "198.18.0.1",
		"::1", "fd00::1", "fe80::1", "::ffff:127.0.0.1",
	}
	for _, raw := range blocked {
		if !isBlockedIP(net.ParseIP(raw)) {
			t.Errorf("isBlockedIP(%s) = false, want true", raw)
		}
	}
	allowed := []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"}
	for _, raw := range allowed {
		if isBlockedIP(net.ParseIP(raw)) {
			t.Errorf("isBlockedIP(%s) = true, want false", raw)
		}
	}
}

func TestValidateFetchURL(t *testing.T) {
	hosts := []string{"www.fcfm.uanl.mx", "fcfm.uanl.mx", "uanl.mx"}
	ok := []string{
		"https://www.fcfm.uanl.mx/avisos/horarios/",
		"https://fcfm.uanl.mx/avisos/x/",
		"https://sub.fcfm.uanl.mx/archivo.pdf",
	}
	for _, raw := range ok {
		if _, err := ValidateFetchURL(raw, hosts); err != nil {
			t.Errorf("ValidateFetchURL(%q) error: %v", raw, err)
		}
	}
	bad := []string{
		"http://example.com/",
		"http://127.0.0.1/",
		"http://169.254.169.254/latest/meta-data/",
		"ftp://www.fcfm.uanl.mx/x.pdf",
		"javascript:alert(1)",
		"https://user:pass@www.fcfm.uanl.mx/x.pdf",
		"https://www.fcfm.uanl.mx.evil.com/x.pdf",
	}
	for _, raw := range bad {
		if _, err := ValidateFetchURL(raw, hosts); err == nil {
			t.Errorf("ValidateFetchURL(%q) expected error", raw)
		}
	}
	if _, err := ValidateFetchURL("http://127.0.0.1/", []string{"127.0.0.1"}); err == nil {
		t.Error("expected literal loopback IP to be blocked even if allowlisted")
	}
}

func TestFetchHorariosPDFRejectsDisallowedDestination(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "%PDF-1.4")
	}))
	defer ts.Close()

	client := NewSafeHTTPClient(2 * time.Second)
	if _, err := FetchHorariosPDF(context.Background(), client, ts.URL, []string{"www.fcfm.uanl.mx"}); err == nil {
		t.Fatal("expected disallowed host error")
	}
	if _, err := FetchHorariosPDF(context.Background(), client, ts.URL, []string{"127.0.0.1"}); err == nil {
		t.Fatal("expected loopback destination to be blocked")
	}
}
