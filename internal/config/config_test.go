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

func TestAllowedHostsAppendsExtraHosts(t *testing.T) {
	c := Load(env(map[string]string{"ALLOWED_HOSTS": " svc-1.us-central1.run.app , ,other.example "}))
	want := []string{"127.0.0.1:8080", "localhost:8080", "svc-1.us-central1.run.app", "other.example"}
	got := c.AllowedHosts()
	if len(got) != len(want) {
		t.Fatalf("hosts = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("hosts[%d] = %q, want %q", i, got[i], want[i])
		}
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

func TestReviewModeAndLoopbackOnlyOllama(t *testing.T) {
	d := Load(env(nil))
	if d.ReviewWithLLM || d.OllamaURL != "http://127.0.0.1:11434" || d.OllamaModel != "qwen3:4b" {
		t.Errorf("defaults = %+v", d)
	}
	c := Load(env(map[string]string{"REVIEW_MODE": " LLM ", "OLLAMA_URL": "http://localhost:9999/", "OLLAMA_MODEL": "m"}))
	if !c.ReviewWithLLM || c.OllamaURL != "http://localhost:9999" || c.OllamaModel != "m" {
		t.Errorf("custom = %+v", c)
	}
	for _, bad := range []string{"https://example.com", "http://10.0.0.5:11434", "http://127.0.0.1@evil.com", "junk"} {
		if got := Load(env(map[string]string{"OLLAMA_URL": bad})).OllamaURL; got != "http://127.0.0.1:11434" {
			t.Errorf("%q must fall back to loopback, got %q", bad, got)
		}
	}
}
