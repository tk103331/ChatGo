// Package remotehostcli implements `chatgo remote <list|exec|upload|download>`.
package remotehostcli

import (
	"context"
	"fmt"
	"strings"

	"chatgo/internal/config"
	"chatgo/internal/remotehost"
)

func Run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	svc := remotehost.New(cfg.RemoteHosts)
	ctx := context.Background()
	switch args[0] {
	case "list":
		for _, name := range svc.Names() {
			fmt.Println(name)
		}
		return nil
	case "exec":
		if len(args) < 3 {
			return fmt.Errorf("用法: chatgo remote exec <host> <命令>")
		}
		out, err := svc.Exec(ctx, args[1], strings.Join(args[2:], " "))
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	case "upload":
		if len(args) < 4 {
			return fmt.Errorf("用法: chatgo remote upload <host> <本地> <远程>")
		}
		out, err := svc.Upload(ctx, args[1], args[2], args[3])
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	case "download":
		if len(args) < 4 {
			return fmt.Errorf("用法: chatgo remote download <host> <远程> <本地>")
		}
		out, err := svc.Download(ctx, args[1], args[2], args[3])
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	default:
		return usage()
	}
}

func usage() error {
	return fmt.Errorf("用法: chatgo remote <list | exec <host> <命令> | upload <host> <本地> <远程> | download <host> <远程> <本地>>")
}
