package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"chatgo/internal/remotehost"
)

func (cw *ChatWindow) remoteHostTool() func(context.Context, string) (string, error) {
	return func(ctx context.Context, args string) (string, error) {
		var in struct {
			Action  string `json:"action"`
			Host    string `json:"host"`
			Command string `json:"command"`
			Local   string `json:"local"`
			Remote  string `json:"remote"`
		}
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return "", fmt.Errorf("参数解析失败: %w", err)
		}
		var hosts = cw.cfg.RemoteHosts
		svc := remotehost.New(hosts)
		switch strings.ToLower(strings.TrimSpace(in.Action)) {
		case "list":
			names := svc.Names()
			if len(names) == 0 {
				return "(没有配置远程主机，请在 config.yaml 的 remote_hosts 中添加)", nil
			}
			return strings.Join(names, "\n"), nil
		case "exec":
			out, err := svc.Exec(ctx, in.Host, in.Command)
			if err != nil {
				return "", err
			}
			return out, nil
		case "upload":
			return svc.Upload(ctx, in.Host, in.Local, in.Remote)
		case "download":
			return svc.Download(ctx, in.Host, in.Remote, in.Local)
		default:
			return "", fmt.Errorf("未知 action %q（应为 list/exec/upload/download）", in.Action)
		}
	}
}
