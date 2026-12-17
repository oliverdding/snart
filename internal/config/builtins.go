package config

// DefaultConfig returns the first-run configuration: a starter OpenAI
// compatible provider and the built-in skills.
func DefaultConfig() *Config {
	c := &Config{
		Version:           CurrentVersion,
		Language:          LanguageZH,
		MainShortcut:      DefaultMainShortcut,
		AutoPaste:         true,
		RestoreClipboard:  true,
		FallbackClipboard: true,
		DefaultProvider:   "openai",
		Providers: []Provider{{
			ID:       "openai",
			Name:     "OpenAI",
			Protocol: ProtocolOpenAIChat,
			BaseURL:  "https://api.openai.com/v1",
			Model:    "gpt-4o-mini",
		}},
		Skills:       BuiltinSkills(),
		Proxy:        Proxy{Mode: ProxySystem},
		HistoryLimit: DefaultHistoryLimit,
	}
	Normalize(c)
	return c
}

func boolPtr(v bool) *bool { return &v }

// BuiltinSkills returns fresh copies of the skills every install starts with.
func BuiltinSkills() []Skill {
	return []Skill{
		{
			ID:          "translate",
			Name:        "翻译",
			Description: "中英互译，保持原文格式",
			Enabled:     true,
			Kind:        KindLLM,
			SystemPrompt: "你是一名专业翻译。将用户提供的文本翻译成目标语言：若原文主要是中文则译为英文，否则译为简体中文。" +
				"只输出译文，不要添加解释或引号，保留原文的段落和格式。",
			Prompt:   "{{text}}",
			Output:   OutputPopup,
			Thinking: boolPtr(false),
		},
		{
			ID:           "explain",
			Name:         "解释",
			Description:  "用清晰易懂的中文解释选中内容",
			Enabled:      true,
			Kind:         KindLLM,
			SystemPrompt: "你是一名知识渊博的讲解者。用清晰、简洁的简体中文解释用户提供的文本，必要时举例说明，并使用 Markdown 排版。",
			Prompt:       "请解释以下内容：\n\n{{text}}",
			Output:       OutputPopup,
		},
		{
			ID:          "polish",
			Name:        "润色",
			Description: "优化表达并自动粘贴回原处",
			Enabled:     true,
			Kind:        KindLLM,
			SystemPrompt: "你是一名专业文字编辑。润色并优化用户提供的文本，使其更通顺、准确、自然，保持原意和原有语言。" +
				"只输出润色后的文本，不要添加解释、标题或引号。",
			Prompt: "{{text}}",
			Output: OutputPaste,
		},
		{
			ID:           "summarize",
			Name:         "总结",
			Description:  "提炼要点，输出 Markdown 摘要",
			Enabled:      true,
			Kind:         KindLLM,
			SystemPrompt: "你是一名专业编辑。用简洁的要点总结用户提供的文本，使用 Markdown，并保持原文语言。",
			Prompt:       "{{text}}",
			Output:       OutputPopup,
		},
		{
			ID:          "web-search",
			Name:        "浏览器搜索",
			Description: "用默认浏览器搜索选中文本",
			Enabled:     true,
			Kind:        KindDirect,
			Output:      OutputNone,
			Delivery: &Delivery{
				Type: DeliveryOpenURL,
				URL:  "https://www.bing.com/search?q={{textURL}}",
			},
		},
	}
}

// FindProvider returns the provider with id, or nil.
func (c *Config) FindProvider(id string) *Provider {
	for i := range c.Providers {
		if c.Providers[i].ID == id {
			return &c.Providers[i]
		}
	}
	return nil
}

// FindSkill returns the skill with id, or nil.
func (c *Config) FindSkill(id string) *Skill {
	for i := range c.Skills {
		if c.Skills[i].ID == id {
			return &c.Skills[i]
		}
	}
	return nil
}

// Clone returns a deep copy safe to mutate independently.
func (c *Config) Clone() *Config {
	if c == nil {
		return nil
	}
	cp := *c
	cp.Providers = append([]Provider(nil), c.Providers...)
	for i := range cp.Providers {
		if c.Providers[i].Temperature != nil {
			v := *c.Providers[i].Temperature
			cp.Providers[i].Temperature = &v
		}
	}
	cp.Skills = make([]Skill, len(c.Skills))
	for i, s := range c.Skills {
		cp.Skills[i] = s
		if s.Thinking != nil {
			v := *s.Thinking
			cp.Skills[i].Thinking = &v
		}
		if s.Delivery != nil {
			d := *s.Delivery
			if s.Delivery.Headers != nil {
				d.Headers = make(map[string]string, len(s.Delivery.Headers))
				for k, v := range s.Delivery.Headers {
					d.Headers[k] = v
				}
			}
			if s.Delivery.Args != nil {
				d.Args = append([]string(nil), s.Delivery.Args...)
			}
			cp.Skills[i].Delivery = &d
		}
	}
	return &cp
}
