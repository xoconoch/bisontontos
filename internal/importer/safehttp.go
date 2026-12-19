package importer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var defaultImportAllowedHosts = []string{
	"www.fcfm.uanl.mx",
	"fcfm.uanl.mx",
	"www.uanl.mx",
	"uanl.mx",
}

// ImportAllowedHostsFromEnv returns the host allowlist used for schedule URL
// imports, configurable through IMPORT_ALLOWED_HOSTS (comma separated).
func ImportAllowedHostsFromEnv() []string {
	raw := strings.TrimSpace(os.Getenv("IMPORT_ALLOWED_HOSTS"))
	if raw == "" {
		return append([]string(nil), defaultImportAllowedHosts...)
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), ".")), "."))
		if host != "" {
			out = append(out, host)
		}
	}
	if len(out) == 0 {
		return append([]string(nil), defaultImportAllowedHosts...)
	}
	return out
}

// NewSafeHTTPClient returns an HTTP client whose dialer rejects loopback,
// private, link-local, multicast and other non-public destinations. It is used
// as the base transport for server-side outbound requests to limit SSRF.
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			var lastErr error
			for _, resolved := range ips {
				if isBlockedIP(resolved.IP) {
					continue
				}
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, fmt.Errorf("destino no permitido")
		},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		ExpectContinueTimeout: time.Second,
		IdleConnTimeout:       60 * time.Second,
	}
	return &http.Client{Timeout: timeout, Transport: transport}
}

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return true
	}
	// IPv4-mapped IPv6 addresses: check the IPv4 form as well.
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 0 || ip4[0] >= 240 {
			return true
		}
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 { // 100.64.0.0/10 CGNAT
			return true
		}
		if ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0 { // 192.0.0.0/24
			return true
		}
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) { // 198.18.0.0/15
			return true
		}
		return false
	}
	// IPv6 unique local addresses fc00::/7.
	if len(ip) == net.IPv6len && (ip[0]&0xfe) == 0xfc {
		return true
	}
	return false
}

// ValidateFetchURL checks that raw is an http(s) URL without userinfo whose
// host is allowed and is not a literal blocked IP.
func ValidateFetchURL(raw string, allowedHosts []string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("url inválida")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("solo se permiten URLs http o https")
	}
	if u.User != nil {
		return nil, fmt.Errorf("url inválida")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return nil, fmt.Errorf("url inválida")
	}
	if len(allowedHosts) == 0 {
		allowedHosts = ImportAllowedHostsFromEnv()
	}
	if !hostAllowed(host, allowedHosts) {
		return nil, fmt.Errorf("el dominio %s no está permitido para importación", host)
	}
	if ip := net.ParseIP(host); ip != nil && isBlockedIP(ip) {
		return nil, fmt.Errorf("el destino no está permitido")
	}
	return u, nil
}

func hostAllowed(host string, allowedHosts []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, raw := range allowedHosts {
		a := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(raw), "."), "."))
		if a == "" {
			continue
		}
		if host == a || strings.HasSuffix(host, "."+a) {
			return true
		}
	}
	return false
}

func fetchWithRedirectPolicy(client *http.Client, ctx context.Context, allowedHosts []string, rawURL string) ([]byte, error) {
	if client == nil {
		client = NewSafeHTTPClient(45 * time.Second)
	}
	c := *client
	prevCheck := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("demasiadas redirecciones")
		}
		if _, err := ValidateFetchURL(req.URL.String(), allowedHosts); err != nil {
			return err
		}
		if prevCheck != nil {
			return prevCheck(req, via)
		}
		return nil
	}
	u, err := ValidateFetchURL(rawURL, allowedHosts)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 Bisontontos/1.0")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("no se pudo descargar (HTTP %d)", resp.StatusCode)
	}
	data, err := ReadAllLimited(resp.Body, 25<<20)
	if err != nil {
		return nil, err
	}
	return data, nil
}
