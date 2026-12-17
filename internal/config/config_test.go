package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfigIsValid(t *testing.T) {
	c := DefaultConfig()
	if err := Validate(c); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
	ids := map[string]bool{}
	for _, s := range c.Skills {
		if ids[s.ID] {
			t.Fatalf("duplicate builtin skill %q", s.ID)
		}
		ids[s.ID] = true
		if !s.Enabled || s.Name == "" || s.Description == "" {
			t.Errorf("builtin skill %q incomplete: %+v", s.ID, s)
		}
	}
	for _, want := range []string{"translate", "explain", "polish", "summarize", "web-search"} {
		if !ids[want] {
			t.Errorf("missing builtin skill %q", want)
		}
	}
	if sk := c.FindSkill("translate"); sk == nil || sk.Thinking == nil || *sk.Thinking {
		t.Errorf("translation should explicitly disable thinking: %+v", sk)
	}
	if sk := c.FindSkill("summarize"); sk == nil || sk.Thinking != nil {
		t.Errorf("other skills should inherit provider thinking: %+v", sk)
	}
	if c.Providers[0].Thinking {
		t.Errorf("provider thinking should default off")
	}
}

func TestValidateRejectsBadConfig(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Config)
	}{
		{"bad language", func(c *Config) { c.Language = "fr" }},
		{"bad proxy mode", func(c *Config) { c.Proxy.Mode = "bogus" }},
		{"duplicate provider", func(c *Config) { c.Providers = append(c.Providers, c.Providers[0]) }},
		{"bad protocol", func(c *Config) { c.Providers[0].Protocol = "grpc" }},
		{"bad base url", func(c *Config) { c.Providers[0].BaseURL = "not a url" }},
		{"bad output", func(c *Config) { c.Skills[0].Output = "email" }},
		{"unknown provider", func(c *Config) { c.Skills[0].Provider = "missing" }},
		{"direct needs delivery", func(c *Config) { c.Skills[4].Delivery = nil }},
		{"webhook needs url", func(c *Config) {
			c.Skills[4].Delivery = &Delivery{Type: DeliveryWebhook}
		}},
		{"webhook bad scheme", func(c *Config) {
			c.Skills[4].Delivery = &Delivery{Type: DeliveryWebhook, URL: "ftp://example.com"}
		}},
		{"command needs command", func(c *Config) {
			c.Skills[4].Delivery = &Delivery{Type: DeliveryCommand}
		}},
		{"bad delivery type", func(c *Config) {
			c.Skills[4].Delivery = &Delivery{Type: "carrier-pigeon"}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := DefaultConfig()
			tc.edit(c)
			if err := Validate(c); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestNormalizeFillsDefaults(t *testing.T) {
	c := &Config{
		Providers: []Provider{{ID: "a"}, {ID: "b", Protocol: ProtocolAnthropic}},
		Skills: []Skill{
			{ID: "x", Delivery: &Delivery{Type: DeliveryWebhook}},
			{ID: "y", Delivery: &Delivery{Type: ""}},
		},
	}
	Normalize(c)
	if c.Language != LanguageZH || c.MainShortcut != DefaultMainShortcut || c.HistoryLimit != DefaultHistoryLimit {
		t.Errorf("general defaults not filled: %+v", c)
	}
	if c.Proxy.Mode != ProxySystem {
		t.Errorf("proxy mode = %q", c.Proxy.Mode)
	}
	if c.DefaultProvider != "a" {
		t.Errorf("default provider = %q, want a", c.DefaultProvider)
	}
	if c.Providers[0].Protocol != ProtocolOpenAIChat || c.Providers[1].Protocol != ProtocolAnthropic {
		t.Errorf("protocols = %+v", c.Providers)
	}
	if c.Skills[0].Kind != KindLLM || c.Skills[0].Output != OutputPopup {
		t.Errorf("skill defaults = %+v", c.Skills[0])
	}
	if c.Skills[0].Delivery.Method != "POST" {
		t.Errorf("webhook method = %q", c.Skills[0].Delivery.Method)
	}
	if c.Skills[1].Delivery != nil {
		t.Errorf("empty delivery type should normalize to nil")
	}
}

func TestLoadOrCreateAndCorruptBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "config.json")
	c, created, err := LoadOrCreate(path)
	if err != nil || !created || c == nil {
		t.Fatalf("first load: c=%v created=%v err=%v", c, created, err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("config perm = %v, want 0600", fi.Mode().Perm())
	}
	c.Language = LanguageEN
	c.Providers[0].APIKey = "secret"
	c.FindSkill("translate").Thinking = nil
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	c2, created2, err := LoadOrCreate(path)
	if err != nil || created2 || c2.Language != LanguageEN || c2.Providers[0].APIKey != "secret" {
		t.Fatalf("reload: c=%+v created=%v err=%v", c2, created2, err)
	}
	if sk := c2.FindSkill("translate"); sk == nil || sk.Thinking == nil || *sk.Thinking {
		t.Errorf("reload did not apply translation thinking default: %+v", sk)
	}

	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	c3, created3, err := LoadOrCreate(path)
	if err == nil || !created3 || c3 == nil || c3.Language != LanguageZH {
		t.Fatalf("corrupt load: c=%v created=%v err=%v", c3, created3, err)
	}
	if _, statErr := os.Stat(path + ".bak"); statErr != nil {
		t.Errorf("corrupt config was not backed up: %v", statErr)
	}
}

func TestExportImportRoundTripKeepsExistingKeys(t *testing.T) {
	c := DefaultConfig()
	c.Providers[0].APIKey = "sk-secret"
	c.Providers = append(c.Providers, Provider{ID: "local", Name: "Local", Protocol: ProtocolAnthropic, BaseURL: "http://localhost:8080", Model: "claude"})
	c.Skills = append(c.Skills, Skill{
		ID: "hook", Name: "Hook", Enabled: true, Kind: KindDirect, Output: OutputNone,
		Delivery: &Delivery{Type: DeliveryWebhook, Method: "POST", URL: "https://example.com/hook", Headers: map[string]string{"X-Token": "t"}, Body: `{"t":"{{textJSON}}"}`},
	})
	if err := Validate(c); err != nil {
		t.Fatal(err)
	}
	data, err := Export(c)
	if err != nil {
		t.Fatal(err)
	}
	var wire Config
	if err := json.Unmarshal(data, &wire); err != nil {
		t.Fatal(err)
	}
	for _, p := range wire.Providers {
		if p.APIKey != "" {
			t.Errorf("export leaked API key for %s", p.ID)
		}
	}
	// Import exported data over the original config: same-ID providers keep
	// their existing keys.
	imported, err := Import(data, c)
	if err != nil {
		t.Fatal(err)
	}
	if got := imported.FindProvider("openai").APIKey; got != "sk-secret" {
		t.Errorf("import lost existing key: %q", got)
	}
	if got := imported.FindProvider("local").APIKey; got != "" {
		t.Errorf("import invented key: %q", got)
	}
	hook := imported.FindSkill("hook")
	if hook == nil || hook.Delivery == nil || hook.Delivery.Headers["X-Token"] != "t" {
		t.Fatalf("custom skill not round-tripped: %+v", hook)
	}
	// Importing into an empty existing config keeps no keys.
	if _, err := Import(data, nil); err != nil {
		t.Fatal(err)
	}
	if empty, err := Import([]byte("{}"), nil); err != nil || empty.Language != LanguageZH || len(empty.Providers) != 0 {
		t.Errorf("importing an empty object should normalize to defaults: %+v %v", empty, err)
	}
	if _, err := Import([]byte(`{"providers":[{"id":"p","protocol":"grpc"}]}`), nil); err == nil {
		t.Error("importing an invalid provider protocol should fail validation")
	}
	if _, err := Import([]byte("not json"), nil); err == nil {
		t.Error("importing garbage should fail")
	}
}

func TestCloneIsDeep(t *testing.T) {
	c := DefaultConfig()
	c.Skills[4].Delivery.Headers = map[string]string{"A": "1"}
	cp := c.Clone()
	cp.Providers[0].Name = "Changed"
	cp.Skills[4].Delivery.Headers["A"] = "2"
	cp.Skills[4].Delivery.URL = "https://changed"
	if c.Providers[0].Name == "Changed" || c.Skills[4].Delivery.Headers["A"] != "1" || c.Skills[4].Delivery.URL == "https://changed" {
		t.Error("Clone shares nested data with the original")
	}
}

func TestNewIDUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := NewID("skill")
		if id == "" || seen[id] {
			t.Fatalf("bad id %q", id)
		}
		seen[id] = true
	}
}
