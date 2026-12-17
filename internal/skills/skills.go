// Package skills renders prompt and delivery templates and sends results to
// third-party systems or local apps.
package skills

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/oliverdding/snart/internal/config"
)

// Vars are the values available to templates.
type Vars struct {
	Text   string
	Result string
	Skill  string
}

func jsonEscape(s string) string {
	b, err := json.Marshal(s)
	if err != nil || len(b) < 2 {
		return ""
	}
	return string(b[1 : len(b)-1])
}

func (v Vars) lookup(name string) (string, bool) {
	switch name {
	case "text":
		return v.Text, true
	case "result":
		return v.Result, true
	case "skill":
		return v.Skill, true
	case "textJSON":
		return jsonEscape(v.Text), true
	case "resultJSON":
		return jsonEscape(v.Result), true
	case "textURL":
		return url.QueryEscape(v.Text), true
	case "resultURL":
		return url.QueryEscape(v.Result), true
	}
	return "", false
}

// Render replaces {{name}} placeholders in tpl. Unknown placeholders are
// left untouched so literal braces in prompts survive.
func Render(tpl string, v Vars) string {
	var b strings.Builder
	rest := tpl
	for {
		i := strings.Index(rest, "{{")
		if i < 0 {
			b.WriteString(rest)
			return b.String()
		}
		j := strings.Index(rest[i+2:], "}}")
		if j < 0 {
			b.WriteString(rest)
			return b.String()
		}
		b.WriteString(rest[:i])
		name := strings.TrimSpace(rest[i+2 : i+2+j])
		if val, ok := v.lookup(name); ok {
			b.WriteString(val)
		} else {
			b.WriteString(rest[i : i+2+j+2])
		}
		rest = rest[i+2+j+2:]
	}
}

// BuildMessages renders the system prompt and user prompt for an LLM skill.
// An empty user prompt sends the selected text as is.
func BuildMessages(s config.Skill, text string) (system, prompt string) {
	v := Vars{Text: text, Skill: s.Name}
	system = Render(s.SystemPrompt, v)
	prompt = Render(s.Prompt, v)
	if strings.TrimSpace(prompt) == "" {
		prompt = text
	}
	return system, prompt
}
