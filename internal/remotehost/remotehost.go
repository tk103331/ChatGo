// Package remotehost runs commands and transfers files on other machines via
// the system's ssh/scp binaries. Hosts are configured in config.yaml.
package remotehost

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"chatgo/internal/config"
)

// Service executes remote operations.
type Service struct {
	Hosts []config.RemoteHost
	// Run runs an external command (injectable in tests).
	Run func(ctx context.Context, name string, args ...string) (string, error)
}

// New builds a service from config.
func New(hosts []config.RemoteHost) *Service { return &Service{Hosts: hosts} }

func (s *Service) run(ctx context.Context, name string, args ...string) (string, error) {
	if s.Run != nil {
		return s.Run(ctx, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s 失败: %v %s", name, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Find resolves a configured host by name.
func (s *Service) Find(name string) (config.RemoteHost, bool) {
	for _, h := range s.Hosts {
		if strings.EqualFold(h.Name, name) {
			return h, true
		}
	}
	return config.RemoteHost{}, false
}

func target(h config.RemoteHost) string {
	if h.User != "" {
		return h.User + "@" + h.Host
	}
	return h.Host
}

func commonSSHArgs(h config.RemoteHost) []string {
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
	if h.Port > 0 {
		args = append(args, "-p", strconv.Itoa(h.Port))
	}
	if h.IdentityFile != "" {
		args = append(args, "-i", h.IdentityFile)
	}
	args = append(args, h.SSHArgs...)
	return args
}

// Exec runs a shell command on the remote host and returns stdout+stderr. When
// Workdir is set, the command runs under that directory.
func (s *Service) Exec(ctx context.Context, name, command string) (string, error) {
	if strings.TrimSpace(command) == "" {
		return "", errors.New("远程命令不能为空")
	}
	h, ok := s.Find(name)
	if !ok {
		return "", fmt.Errorf("未找到远程主机 %q（请在 config.yaml 的 remote_hosts 中配置）", name)
	}
	remoteCmd := command
	if h.Workdir != "" {
		remoteCmd = "cd " + shellQuote(h.Workdir) + " && " + command
	}
	args := append(commonSSHArgs(h), target(h), remoteCmd)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	return s.run(ctx, "ssh", args...)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Upload copies a local file to a remote path with scp.
func (s *Service) Upload(ctx context.Context, name, local, remote string) (string, error) {
	h, ok := s.Find(name)
	if !ok {
		return "", fmt.Errorf("未找到远程主机 %q", name)
	}
	if strings.TrimSpace(local) == "" || strings.TrimSpace(remote) == "" {
		return "", errors.New("需要本地路径和远程路径")
	}
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
	if h.Port > 0 {
		args = append(args, "-P", strconv.Itoa(h.Port))
	}
	if h.IdentityFile != "" {
		args = append(args, "-i", h.IdentityFile)
	}
	args = append(args, local, target(h)+":"+remote)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	return s.run(ctx, "scp", args...)
}

// Download copies a remote file to a local path with scp.
func (s *Service) Download(ctx context.Context, name, remote, local string) (string, error) {
	h, ok := s.Find(name)
	if !ok {
		return "", fmt.Errorf("未找到远程主机 %q", name)
	}
	if strings.TrimSpace(local) == "" || strings.TrimSpace(remote) == "" {
		return "", errors.New("需要本地路径和远程路径")
	}
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
	if h.Port > 0 {
		args = append(args, "-P", strconv.Itoa(h.Port))
	}
	if h.IdentityFile != "" {
		args = append(args, "-i", h.IdentityFile)
	}
	args = append(args, target(h)+":"+remote, local)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	return s.run(ctx, "scp", args...)
}

// Names lists configured host names.
func (s *Service) Names() []string {
	out := make([]string, 0, len(s.Hosts))
	for _, h := range s.Hosts {
		out = append(out, h.Name)
	}
	return out
}
