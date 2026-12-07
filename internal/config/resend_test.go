package config

import (
	"github.com/spf13/viper"
	"os"
	"testing"
)

func TestResendBaseURL(t *testing.T) {
	for _, raw := range []string{"", "https://api.resend.com", "https://mail.example.com:8443/", "http://127.0.0.1:12345", "http://[::1]:4567/"} {
		if _, err := ResendBaseURL(raw); err != nil {
			t.Errorf("valid %q: %v", raw, err)
		}
	}
	for _, raw := range []string{" https://api.resend.com", "https://api.resend.com ", "http://localhost:123", "http://192.168.1.2", "http://127.0.0.1.evil.test", "https://a@b", "https://host/a", "https://host/%2f", "https://host?q=x", "https://host?", "https://host#", "https://host#fragment", "ftp://host", "//host", "https://", "https://host:", "https://host:0", "https://host:65536", "https://host:abc", "https://host\\evil"} {
		if _, err := ResendBaseURL(raw); err == nil {
			t.Errorf("accepted unsafe %q", raw)
		}
	}
}

func TestLoadConfigRejectsUnsafeResendEndpoint(t *testing.T) {
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd); viper.Reset() })
	viper.Reset()
	t.Setenv("RESEND_BASE_URL", "http://remote.example")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("unsafe endpoint accepted by startup config")
	}
}
