package config

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ResendBaseURL validates trusted operator configuration, never request input.
// Plain HTTP is restricted to literal loopback addresses for isolated fixtures.
func ResendBaseURL(raw string) (string, error) {
	if raw == "" {
		return "https://api.resend.com/", nil
	}
	u, err := url.Parse(raw)
	invalid := func() (string, error) {
		return "", fmt.Errorf("RESEND_BASE_URL must be an HTTPS origin or HTTP literal-loopback origin without credentials, path, query or fragment")
	}
	if err != nil || strings.TrimSpace(raw) != raw || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") || (u.Path != "" && u.Path != "/") || u.RawPath != "" {
		return invalid()
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return invalid()
	}
	if strings.HasSuffix(u.Host, ":") {
		return invalid()
	}
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return invalid()
		}
	}
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		if ip == nil || !ip.IsLoopback() {
			return invalid()
		}
	}
	u.Path = "/"
	return u.String(), nil
}
