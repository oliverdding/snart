// Package config holds Snart's persisted settings: providers, skills,
// proxy and general preferences.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const CurrentVersion = 1

const (
	LanguageZH = "zh"
	LanguageEN = "en"
)

const (
	ProtocolOpenAIChat      = "openai-chat"
	ProtocolOpenAIResponses = "openai-responses"
	ProtocolAnthropic       = "anthropic"
	ProtocolGemini          = "gemini"
)

const (
	KindLLM    = "llm"
	KindDirect = "direct"
)

const (
	OutputPopup     = "popup"
	OutputPaste     = "paste"
	OutputClipboard = "clipboard"
	OutputNone      = "none"
)

const (
	DeliveryWebhook = "webhook"
	DeliveryOpenURL = "open-url"
	DeliveryCommand = "command"
)

const (
	ProxySystem = "system"
	ProxyNone   = "none"
	ProxyCustom = "custom"
)

const (
	DefaultMainShortcut = "CmdOrCtrl+Alt+S"
	DefaultHistoryLimit = 100
	MaxHistoryLimit     = 1000
)

// Config is everything Snart stores on disk.
type Config struct {
	Version           int        `json:"version"`
	Language          string     `json:"language"`
	MainShortcut      string     `json:"mainShortcut"`
	AutoPaste         bool       `json:"autoPaste"`
	RestoreClipboard  bool       `json:"restoreClipboard"`
	FallbackClipboard bool       `json:"fallbackClipboard"`
	DefaultProvider   string     `json:"defaultProvider"`
	Providers         []Provider `json:"providers"`
	Skills            []Skill    `json:"skills"`
	Proxy             Proxy      `json:"proxy"`
	HistoryLimit      int        `json:"historyLimit"`
}

// Provider is an LLM endpoint.
type Provider struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Protocol    string   `json:"protocol"`
	BaseURL     string   `json:"baseUrl"`
	APIKey      string   `json:"apiKey"`
	Model       string   `json:"model"`
	Thinking    bool     `json:"thinking"`
	MaxTokens   int      `json:"maxTokens,omitempty"`
	Temperature *float64 `json:"temperature,omitempty"`
}

// Skill is an action shown in the panel and bound to an optional shortcut.
type Skill struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Enabled      bool      `json:"enabled"`
	Kind         string    `json:"kind"`
	SystemPrompt string    `json:"systemPrompt,omitempty"`
	Prompt       string    `json:"prompt,omitempty"`
	Provider     string    `json:"provider,omitempty"`
	Model        string    `json:"model,omitempty"`
	Thinking     *bool     `json:"thinking,omitempty"`
	Output       string    `json:"output"`
	Shortcut     string    `json:"shortcut,omitempty"`
	Delivery     *Delivery `json:"delivery,omitempty"`
}

// Delivery sends text or a result to a third-party system or local app.
type Delivery struct {
	Type    string            `json:"type"`
	Method  string            `json:"method,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Shell   bool              `json:"shell,omitempty"`
}

// Proxy is how LLM and webhook HTTP requests reach the network.
type Proxy struct {
	Mode string `json:"mode"`
	URL  string `json:"url,omitempty"`
}

// NewID returns a short random identifier with a readable prefix.
func NewID(prefix string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

// Normalize fills defaults in place without dropping user data.
func Normalize(c *Config) {
	if c.Version == 0 {
		c.Version = CurrentVersion
	}
	if c.Language != LanguageZH && c.Language != LanguageEN {
		c.Language = LanguageZH
	}
	if strings.TrimSpace(c.MainShortcut) == "" {
		c.MainShortcut = DefaultMainShortcut
	}
	if c.HistoryLimit <= 0 {
		c.HistoryLimit = DefaultHistoryLimit
	}
	if c.HistoryLimit > MaxHistoryLimit {
		c.HistoryLimit = MaxHistoryLimit
	}
	if c.Proxy.Mode != ProxySystem && c.Proxy.Mode != ProxyNone && c.Proxy.Mode != ProxyCustom {
		c.Proxy.Mode = ProxySystem
	}
	c.Proxy.URL = strings.TrimSpace(c.Proxy.URL)
	for i := range c.Providers {
		p := &c.Providers[i]
		if p.Protocol == "" {
			p.Protocol = ProtocolOpenAIChat
		}
		p.Name = strings.TrimSpace(p.Name)
		p.BaseURL = strings.TrimSpace(p.BaseURL)
		p.Model = strings.TrimSpace(p.Model)
	}
	for i := range c.Skills {
		s := &c.Skills[i]
		if s.Kind == "" {
			s.Kind = KindLLM
		}
		if s.Output == "" {
			s.Output = OutputPopup
		}
		if s.Delivery != nil {
			if s.Delivery.Type == "" {
				s.Delivery = nil
			} else {
				s.Delivery.Method = strings.ToUpper(strings.TrimSpace(s.Delivery.Method))
				if s.Delivery.Type == DeliveryWebhook && s.Delivery.Method == "" {
					s.Delivery.Method = "POST"
				}
				s.Delivery.URL = strings.TrimSpace(s.Delivery.URL)
			}
		}
	}
	if len(c.Providers) > 0 {
		found := false
		for _, p := range c.Providers {
			if p.ID == c.DefaultProvider {
				found = true
				break
			}
		}
		if !found {
			c.DefaultProvider = c.Providers[0].ID
		}
	} else {
		c.DefaultProvider = ""
	}
}

// migrateBuiltinThinking applies defaults introduced after a config was
// first written, without overriding an explicit per-skill choice.
func migrateBuiltinThinking(c *Config) {
	for i := range c.Skills {
		s := &c.Skills[i]
		if s.ID == "translate" && s.Thinking == nil {
			off := false
			s.Thinking = &off
		}
	}
}

// Validate reports whether c can be used. It does not require API keys, so
// local endpoints without authentication are valid.
func Validate(c *Config) error {
	switch c.Language {
	case LanguageZH, LanguageEN:
	default:
		return fmt.Errorf("unsupported language %q", c.Language)
	}
	switch c.Proxy.Mode {
	case ProxySystem, ProxyNone:
	case ProxyCustom:
		// The URL is validated when a request is made, so editing it can be
		// saved halfway through typing.
	default:
		return fmt.Errorf("unsupported proxy mode %q", c.Proxy.Mode)
	}
	seenP := map[string]bool{}
	for i, p := range c.Providers {
		where := fmt.Sprintf("provider %d", i+1)
		if p.ID == "" {
			return fmt.Errorf("%s: missing id", where)
		}
		if seenP[p.ID] {
			return fmt.Errorf("duplicate provider id %q", p.ID)
		}
		seenP[p.ID] = true
		switch p.Protocol {
		case ProtocolOpenAIChat, ProtocolOpenAIResponses, ProtocolAnthropic, ProtocolGemini:
		default:
			return fmt.Errorf("%s: unsupported protocol %q", where, p.Protocol)
		}
		if p.BaseURL != "" {
			u, err := url.Parse(p.BaseURL)
			if err != nil || u.Scheme == "" || u.Host == "" {
				return fmt.Errorf("%s: invalid base URL %q", where, p.BaseURL)
			}
		}
		if p.MaxTokens < 0 {
			return fmt.Errorf("%s: maxTokens cannot be negative", where)
		}
		if p.Temperature != nil && (*p.Temperature < 0 || *p.Temperature > 2) {
			return fmt.Errorf("%s: temperature must be between 0 and 2", where)
		}
	}
	seenS := map[string]bool{}
	for i, s := range c.Skills {
		where := fmt.Sprintf("skill %d", i+1)
		if s.ID == "" {
			return fmt.Errorf("%s: missing id", where)
		}
		if s.ID == "main" {
			return fmt.Errorf("%s: skill id %q is reserved", where, s.ID)
		}
		if seenS[s.ID] {
			return fmt.Errorf("duplicate skill id %q", s.ID)
		}
		seenS[s.ID] = true
		switch s.Kind {
		case KindLLM, KindDirect:
		default:
			return fmt.Errorf("%s: unsupported kind %q", where, s.Kind)
		}
		switch s.Output {
		case OutputPopup, OutputPaste, OutputClipboard, OutputNone:
		default:
			return fmt.Errorf("%s: unsupported output %q", where, s.Output)
		}
		if s.Provider != "" && !seenP[s.Provider] {
			return fmt.Errorf("%s: unknown provider %q", where, s.Provider)
		}
		if s.Kind == KindDirect && s.Delivery == nil {
			return fmt.Errorf("%s: a direct skill needs a delivery", where)
		}
		if d := s.Delivery; d != nil {
			switch d.Type {
			case DeliveryWebhook:
				if d.URL == "" {
					return fmt.Errorf("%s: webhook requires a URL", where)
				}
				u, err := url.Parse(d.URL)
				if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
					return fmt.Errorf("%s: invalid webhook URL %q", where, d.URL)
				}
				m := strings.ToUpper(d.Method)
				if m == "" {
					m = "POST"
				}
				switch m {
				case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD":
				default:
					return fmt.Errorf("%s: unsupported webhook method %q", where, d.Method)
				}
			case DeliveryOpenURL:
				if d.URL == "" {
					return fmt.Errorf("%s: open-url requires a URL", where)
				}
			case DeliveryCommand:
				if strings.TrimSpace(d.Command) == "" && len(d.Args) == 0 {
					return fmt.Errorf("%s: command requires a command or args", where)
				}
			default:
				return fmt.Errorf("%s: unsupported delivery type %q", where, d.Type)
			}
		}
	}
	return nil
}

// MarshalJSONDocument returns indented JSON with a trailing newline.
func MarshalJSONDocument(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Export returns a copy of c with all API keys removed.
func Export(c *Config) ([]byte, error) {
	cp := *c
	cp.Providers = append([]Provider(nil), c.Providers...)
	for i := range cp.Providers {
		cp.Providers[i].APIKey = ""
	}
	return MarshalJSONDocument(&cp)
}

// Import parses exported or hand-written JSON. API keys left empty keep the
// key of the provider with the same ID in existing, when there is one.
func Import(data []byte, existing *Config) (*Config, error) {
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("invalid config JSON: %w", err)
	}
	if c.Providers == nil {
		c.Providers = []Provider{}
	}
	if c.Skills == nil {
		c.Skills = []Skill{}
	}
	if c.HistoryLimit == 0 {
		c.HistoryLimit = DefaultHistoryLimit
	}
	Normalize(&c)
	migrateBuiltinThinking(&c)
	if err := Validate(&c); err != nil {
		return nil, err
	}
	if existing != nil {
		keys := map[string]string{}
		for _, p := range existing.Providers {
			keys[p.ID] = p.APIKey
		}
		for i := range c.Providers {
			if c.Providers[i].APIKey == "" {
				if k := keys[c.Providers[i].ID]; k != "" {
					c.Providers[i].APIKey = k
				}
			}
		}
	}
	return &c, nil
}

// LoadOrCreate reads the config at path. When the file is missing it writes
// DefaultConfig and reports created=true. A corrupt file is kept as a .bak
// copy and replaced with defaults.
func LoadOrCreate(path string) (cfg *Config, created bool, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg = DefaultConfig()
		if err := Save(path, cfg); err != nil {
			return nil, true, err
		}
		return cfg, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		backup := path + ".bak"
		_ = os.WriteFile(backup, b, 0o600)
		cfg = DefaultConfig()
		if serr := Save(path, cfg); serr != nil {
			return nil, true, serr
		}
		return cfg, true, fmt.Errorf("config was unreadable (%v); kept a copy at %s and restored defaults", err, backup)
	}
	if c.Providers == nil {
		c.Providers = []Provider{}
	}
	if c.Skills == nil {
		c.Skills = []Skill{}
	}
	Normalize(&c)
	migrateBuiltinThinking(&c)
	return &c, false, nil
}

// Save writes c atomically with owner-only permissions, since it contains
// API keys.
func Save(path string, c *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := MarshalJSONDocument(c)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, b, 0o600)
}

// WriteFileAtomic writes data to a temporary file beside path and renames it
// over path.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(name)
	}
	if err := tmp.Chmod(perm); err != nil && !errors.Is(err, os.ErrPermission) {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
