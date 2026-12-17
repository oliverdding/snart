package skills

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/oliverdding/snart/internal/config"
)

// Deliverer executes a skill's external delivery action.
type Deliverer struct {
	HTTP    *http.Client
	OpenURL func(string) error
	Timeout time.Duration // per delivery; 30s when zero
}

func (d *Deliverer) timeout() time.Duration {
	if d != nil && d.Timeout > 0 {
		return d.Timeout
	}
	return 30 * time.Second
}

// Deliver runs dl with vars and returns a short human-readable detail such
// as "HTTP 200", the host opened or command output.
func (d *Deliverer) Deliver(ctx context.Context, dl config.Delivery, vars Vars) (string, error) {
	if strings.TrimSpace(vars.Skill) == "" {
		// Skill name is optional in templates, nothing to do.
		_ = vars
	}
	switch dl.Type {
	case config.DeliveryWebhook:
		return d.webhook(ctx, dl, vars)
	case config.DeliveryOpenURL:
		return d.openURL(dl, vars)
	case config.DeliveryCommand:
		return runCommand(ctx, d.timeout(), dl, vars)
	default:
		return "", fmt.Errorf("unsupported delivery type %q", dl.Type)
	}
}

func truncate(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

func (d *Deliverer) webhook(ctx context.Context, dl config.Delivery, vars Vars) (string, error) {
	method := strings.ToUpper(strings.TrimSpace(dl.Method))
	if method == "" {
		method = http.MethodPost
	}
	target := Render(dl.URL, vars)
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("invalid webhook URL %q", target)
	}
	var body io.Reader
	if method != http.MethodGet && method != http.MethodHead {
		b := Render(dl.Body, vars)
		if b != "" {
			body = strings.NewReader(b)
		}
	}
	cctx, cancel := context.WithTimeout(ctx, d.timeout())
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, method, target, body)
	if err != nil {
		return "", err
	}
	for k, v := range dl.Headers {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, Render(v, vars))
		}
	}
	if body != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := (*http.Client)(nil)
	if d != nil {
		hc = d.HTTP
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	detail := fmt.Sprintf("HTTP %d", resp.StatusCode)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(rb))
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return "", fmt.Errorf("%s: %s", detail, truncate(msg, 300))
	}
	return detail, nil
}

func (d *Deliverer) openURL(dl config.Delivery, vars Vars) (string, error) {
	target := strings.TrimSpace(Render(dl.URL, vars))
	u, err := url.Parse(target)
	if err != nil || u.Scheme == "" {
		return "", fmt.Errorf("invalid URL %q", target)
	}
	open := func(string) error { return errors.New("opening URLs is unavailable") }
	if d != nil && d.OpenURL != nil {
		open = d.OpenURL
	}
	if err := open(target); err != nil {
		return "", err
	}
	detail := truncate(target, 80)
	if (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		detail = u.Host
	} else {
		detail = u.Scheme + ":"
	}
	return detail, nil
}

func runCommand(ctx context.Context, timeout time.Duration, dl config.Delivery, vars Vars) (string, error) {
	var name string
	var args []string
	if dl.Shell {
		line := Render(dl.Command, vars)
		if strings.TrimSpace(line) == "" {
			line = Render(strings.Join(dl.Args, " "), vars)
		}
		if strings.TrimSpace(line) == "" {
			return "", errors.New("command is empty")
		}
		if runtime.GOOS == "windows" {
			name, args = "cmd", []string{"/C", line}
		} else {
			name, args = "sh", []string{"-c", line}
		}
	} else {
		if strings.TrimSpace(dl.Command) != "" {
			name = Render(dl.Command, vars)
			for _, a := range dl.Args {
				args = append(args, Render(a, vars))
			}
		} else if len(dl.Args) > 0 {
			name = Render(dl.Args[0], vars)
			for _, a := range dl.Args[1:] {
				args = append(args, Render(a, vars))
			}
		}
		if strings.TrimSpace(name) == "" {
			return "", errors.New("command is empty")
		}
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	cmd.Env = append(os.Environ(),
		"SNART_TEXT="+vars.Text,
		"SNART_RESULT="+vars.Result,
		"SNART_SKILL="+vars.Skill,
	)
	hideWindow(cmd)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	runErr := cmd.Run()
	text := strings.TrimSpace(out.String())
	if runErr != nil {
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("command timed out after %s", timeout)
		}
		if text != "" {
			return "", fmt.Errorf("%v: %s", runErr, truncate(text, 300))
		}
		return "", runErr
	}
	if text == "" {
		return "OK", nil
	}
	return truncate(text, 120), nil
}
