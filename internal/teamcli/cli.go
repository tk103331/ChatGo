// Package teamcli implements `chatgo team serve|invite|create|archive|join|
// channels|post|read`.
package teamcli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"chatgo/internal/team"
)

func Run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	switch args[0] {
	case "serve":
		return serve(args[1:])
	case "invite":
		return withAdmin(func(c *team.Client) error {
			ttl := 168
			if len(args) > 1 {
				if n, err := strconv.Atoi(args[1]); err == nil && n > 0 {
					ttl = n
				}
			}
			code, exp, err := c.CreateInvite(ttl)
			if err != nil {
				return err
			}
			fmt.Printf("邀请码: %s\n过期时间: %s\n成员加入: chatgo team join %s %s <名字>\n", code, exp.Local().Format("2006-01-02 15:04"), c.URL, code)
			return nil
		})
	case "create":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo team create <频道名>")
		}
		return withAdmin(func(c *team.Client) error {
			ch, err := c.CreateChannel(strings.Join(args[1:], " "))
			if err != nil {
				return err
			}
			fmt.Printf("已创建频道 %s (%s)\n", ch.Name, ch.ID)
			return nil
		})
	case "archive":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo team archive <频道名/ID>")
		}
		return withAdmin(func(c *team.Client) error {
			return c.ArchiveChannel(args[1], true)
		})
	case "join":
		if len(args) < 4 {
			return fmt.Errorf("用法: chatgo team join <url> <邀请码> <名字>")
		}
		_, mc, err := team.Join(strings.TrimRight(args[1], "/"), args[2], strings.Join(args[3:], " "))
		if err != nil {
			return err
		}
		if err := team.SaveClient(mc); err != nil {
			return err
		}
		fmt.Printf("已加入团队，身份：%s\n", mc.Name)
		return nil
	case "channels":
		c, err := memberClient()
		if err != nil {
			return err
		}
		chs, err := c.Channels()
		if err != nil {
			return err
		}
		for _, ch := range chs {
			arch := ""
			if ch.Archived {
				arch = " [已归档]"
			}
			fmt.Printf("%-20s %-18s %d 条消息%s\n", ch.Name, ch.ID, ch.Messages, arch)
		}
		return nil
	case "post":
		if len(args) < 3 {
			return fmt.Errorf("用法: chatgo team post <频道> <消息>")
		}
		c, err := memberClient()
		if err != nil {
			return err
		}
		msg, err := c.Post(args[1], strings.Join(args[2:], " "), "")
		if err != nil {
			return err
		}
		fmt.Printf("已发送 [%s] %s\n", msg.Author, msg.Text)
		return nil
	case "read":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo team read <频道> [--limit N]")
		}
		limit := 50
		for i := 2; i < len(args); i++ {
			if args[i] == "--limit" && i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					limit = n
				}
			}
		}
		c, err := memberClient()
		if err != nil {
			return err
		}
		msgs, err := c.Messages(args[1], limit)
		if err != nil {
			return err
		}
		for _, m := range msgs {
			fmt.Printf("[%s] %s：%s\n", m.CreatedAt.Local().Format("01-02 15:04"), m.Author, m.Text)
		}
		return nil
	default:
		return usage()
	}
}

func usage() error {
	return fmt.Errorf("用法: chatgo team <serve | invite [ttl小时] | create <频道> | archive <频道> | join <url> <邀请码> <名字> | channels | post <频道> <消息> | read <频道>>")
}

func serve(args []string) error {
	addr := "127.0.0.1:23111"
	name := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-addr":
			if i+1 < len(args) {
				addr = args[i+1]
				i++
			}
		case "-name":
			if i+1 < len(args) {
				name = args[i+1]
				i++
			}
		}
	}
	h, err := team.NewHost("", name)
	if err != nil {
		return err
	}
	url, err := h.Start(addr)
	if err != nil {
		return err
	}
	fmt.Printf("团队主机已启动: %s\n管理令牌: %s\n", url, h.AdminToken())
	fmt.Println("按 Ctrl+C 停止")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	return h.Close()
}

func adminClient() (*team.Client, error) {
	p, err := team.HostInfoPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("团队主机未运行：请先启用 team.host 或运行 chatgo team serve")
	}
	var info team.HostInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	return &team.Client{URL: info.URL, Token: info.AdminToken, HTTP: httpClient()}, nil
}

func memberClient() (*team.Client, error) {
	mc, err := team.LoadClient()
	if err != nil {
		return nil, fmt.Errorf("尚未加入团队：先运行 chatgo team join <url> <邀请码> <名字>")
	}
	return &team.Client{URL: mc.URL, Token: mc.Token, MemberID: mc.MemberID, Name: mc.Name, HTTP: httpClient()}, nil
}

func withAdmin(fn func(*team.Client) error) error {
	c, err := adminClient()
	if err != nil {
		return err
	}
	return fn(c)
}

func httpClient() *http.Client { return &http.Client{Timeout: 30 * time.Second} }
