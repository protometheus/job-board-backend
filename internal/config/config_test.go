package config

import "testing"

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaultsAreLocalOnly(t *testing.T) {
	c := Load(env(nil))
	if c.Host != "127.0.0.1" || c.Port != 8080 || !c.IsLocalOnly() || c.PageSize != 25 {
		t.Errorf("defaults = %+v", c)
	}
	if len(c.AllowedOrigins) != 3 || c.AllowedOrigins[0] != "http://127.0.0.1:3000" ||
		c.AllowedOrigins[2] != "chrome-extension://hplmfekkgbifcdnghiplkfjbafalnegb" {
		t.Errorf("origins = %v", c.AllowedOrigins)
	}
	if hosts := c.AllowedHosts(); hosts[0] != "127.0.0.1:8080" || hosts[1] != "localhost:8080" {
		t.Errorf("hosts = %v", hosts)
	}
}

func TestValuesAreClamped(t *testing.T) {
	c := Load(env(map[string]string{"PORT": "99999", "BOARDS_PAGE_SIZE": "1", "ALLOWED_ORIGINS": " http://a , ,http://b "}))
	if c.Port != 65535 || c.PageSize != 5 {
		t.Errorf("clamped = %+v", c)
	}
	if len(c.AllowedOrigins) != 2 || c.AllowedOrigins[1] != "http://b" {
		t.Errorf("origins = %v", c.AllowedOrigins)
	}
	if Load(env(map[string]string{"PORT": "junk"})).Port != 8080 {
		t.Error("invalid numbers fall back to the default")
	}
}
