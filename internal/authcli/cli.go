// Package authcli implements `chatgo auth login|status|logout` for
// subscription providers configured with OAuth device-code endpoints.
package authcli

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/providerauth"
)

func Run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	switch args[0] {
	case "login":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo auth login <provider名称>")
		}
		idx := findProvider(cfg, args[1])
		if idx < 0 {
			return fmt.Errorf("未找到 Provider %q", args[1])
		}
		p := &cfg.Providers[idx]
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := providerauth.Login(ctx, p, nil, func(s string) { fmt.Println(s) }, openBrowser); err != nil {
			return err
		}
		if err := config.SaveConfig(cfg); err != nil {
			return err
		}
		fmt.Printf("登录成功，已保存 %s 的 OAuth 令牌\n", p.Name)
		return nil
	case "status":
		for i := range cfg.Providers {
			p := &cfg.Providers[i]
			if p.OAuth == nil {
				continue
			}
			if len(args) > 1 && !strings.EqualFold(p.Name, args[1]) {
				continue
			}
			state := "未登录"
			if p.OAuth.AccessToken != "" {
				state = "已登录"
				if !p.OAuth.ExpiresAt.IsZero() {
					if time.Now().After(p.OAuth.ExpiresAt) {
						state = "已过期（将自动刷新）"
					} else {
						state += "，有效期至 " + p.OAuth.ExpiresAt.Local().Format("01-02 15:04")
					}
				}
			}
			fmt.Printf("%-20s %-24s refresh=%v\n", p.Name, state, p.OAuth.RefreshToken != "")
		}
		return nil
	case "logout":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo auth logout <provider名称>")
		}
		idx := findProvider(cfg, args[1])
		if idx < 0 {
			return fmt.Errorf("未找到 Provider %q", args[1])
		}
		providerauth.Logout(&cfg.Providers[idx])
		if err := config.SaveConfig(cfg); err != nil {
			return err
		}
		fmt.Printf("已清除 %s 的 OAuth 令牌\n", cfg.Providers[idx].Name)
		return nil
	default:
		return usage()
	}
}

func findProvider(cfg *config.Config, name string) int {
	for i := range cfg.Providers {
		if strings.EqualFold(cfg.Providers[i].Name, name) {
			return i
		}
	}
	return -1
}

func usage() error {
	return fmt.Errorf("用法: chatgo auth <login <provider> | status [provider] | logout <provider>>")
}

func openBrowser(u string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		if _, err := exec.LookPath("xdg-open"); err == nil {
			cmd = exec.Command("xdg-open", u)
		} else {
			return
		}
	}
	_ = cmd.Start()
}
