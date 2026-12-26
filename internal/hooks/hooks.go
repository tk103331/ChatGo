// Package hooks loads user-configured shell command hooks from
// ~/.chatgo/hooks.json (compatible with the Claude Code hook protocol).
//
// Each event is a list of rules. A rule's matcher is a regular expression
// matched against the tool name (or prompt text). Its commands receive a JSON
// payload on stdin. Exit code 0 allows; exit code 2 blocks. stdout can carry a
// JSON object {decision, reason, updatedInput}.
package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// CommandConfig is one shell command hook.
type CommandConfig struct {
	Type    string `json:"type"` // "command"
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"` // milliseconds, default 10000
	Enabled *bool  `json:"enabled,omitempty"`
}

// RuleConfig groups commands under a matcher.
type RuleConfig struct {
	Matcher string          `json:"matcher,omitempty"`
	Hooks   []CommandConfig `json:"hooks"`
}

// FileConfig is the hooks.json shape.
type FileConfig struct {
	Hooks map[string][]RuleConfig `json:"hooks"`
}

// Result is the outcome of running the matching hooks for one event.
type Result struct {
	Blocked      bool
	Reason       string
	UpdatedInput json.RawMessage
}

// Manager reads and runs hooks. A missing config file means no hooks.
type Manager struct {
	mu       sync.Mutex
	path     string
	modTime  time.Time
	size     int64
	cfg      FileConfig
	loaded   bool
	disabled bool
}

// New returns a manager for path; an empty path uses ~/.chatgo/hooks.json.
func New(path string) *Manager {
	if path == "" {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, ".chatgo", "hooks.json")
		}
	}
	return &Manager{path: path}
}

// Path returns the hooks file path.
func (m *Manager) Path() string { return m.path }

func (m *Manager) load() FileConfig {
	if m == nil || m.path == "" {
		return FileConfig{}
	}
	info, err := os.Stat(m.path)
	if err != nil {
		m.mu.Lock()
		m.cfg = FileConfig{}
		m.loaded = true
		m.mu.Unlock()
		return FileConfig{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loaded && info.ModTime().Equal(m.modTime) && info.Size() == m.size {
		return m.cfg
	}
	data, err := os.ReadFile(m.path)
	if err != nil {
		return m.cfg
	}
	var cfg FileConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		// Keep the last good configuration rather than failing every tool call.
		return m.cfg
	}
	m.cfg = cfg
	m.modTime = info.ModTime()
	m.size = info.Size()
	m.loaded = true
	return cfg
}

// Run executes all hooks for event whose matcher matches subject.
func (m *Manager) Run(ctx context.Context, event, subject string, payload any) (Result, error) {
	cfg := m.load()
	rules := cfg.Hooks[event]
	if len(rules) == 0 {
		return Result{}, nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return Result{}, err
	}
	var out Result
	for _, rule := range rules {
		if !matcherMatches(rule.Matcher, subject) {
			continue
		}
		for _, cmdCfg := range rule.Hooks {
			if !commandEnabled(cmdCfg) || strings.TrimSpace(cmdCfg.Command) == "" {
				continue
			}
			res, err := runCommand(ctx, cmdCfg, raw)
			if err != nil {
				return out, err
			}
			if res.Blocked {
				return res, nil
			}
			if len(res.UpdatedInput) > 0 {
				out.UpdatedInput = res.UpdatedInput
			}
			if res.Reason != "" {
				out.Reason = res.Reason
			}
		}
	}
	return out, nil
}

func matcherMatches(pattern, subject string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || pattern == ".*" || pattern == "*" {
		return true
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false
	}
	return re.MatchString(subject)
}

func commandEnabled(c CommandConfig) bool {
	return c.Enabled == nil || *c.Enabled
}

type commandOutput struct {
	Decision     string          `json:"decision"`
	Reason       string          `json:"reason"`
	UpdatedInput json.RawMessage `json:"updatedInput"`
}

func runCommand(ctx context.Context, cfg CommandConfig, stdin []byte) (Result, error) {
	timeout := time.Duration(cfg.Timeout) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(cctx, "cmd", "/C", cfg.Command)
	} else {
		cmd = exec.CommandContext(cctx, "sh", "-c", cfg.Command)
	}
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exitCode = ee.ExitCode()
		} else if cctx.Err() != nil {
			return Result{}, cctx.Err()
		} else {
			return Result{}, err
		}
	}
	out := Result{}
	var parsed commandOutput
	if strings.TrimSpace(stdout.String()) != "" {
		if json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &parsed) == nil {
			if strings.EqualFold(parsed.Decision, "block") || strings.EqualFold(parsed.Decision, "deny") {
				out.Blocked = true
			}
			out.Reason = parsed.Reason
			if len(parsed.UpdatedInput) > 0 && string(parsed.UpdatedInput) != "null" {
				out.UpdatedInput = parsed.UpdatedInput
			}
		} else if exitCode == 2 {
			out.Reason = strings.TrimSpace(stdout.String())
		}
	}
	if exitCode == 2 {
		out.Blocked = true
		if out.Reason == "" {
			out.Reason = strings.TrimSpace(stderr.String())
		}
		if out.Reason == "" {
			out.Reason = "hook blocked this action"
		}
	}
	return out, nil
}
