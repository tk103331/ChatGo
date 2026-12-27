// Package computerusecli implements `chatgo computeruse <action>`.
package computerusecli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"chatgo/internal/computeruse"
)

func Run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	svc := &computeruse.Service{}
	ctx := context.Background()
	switch args[0] {
	case "status":
		fmt.Printf("platform=%s\n", svc.Info()["platform"])
		return nil
	case "screenshot":
		dir := ""
		if len(args) > 1 {
			dir = args[1]
		}
		path, err := svc.Screenshot(ctx, dir)
		if err != nil {
			return err
		}
		fmt.Println(path)
		return nil
	case "move", "click":
		if len(args) < 3 {
			return fmt.Errorf("用法: chatgo computeruse %s <x> <y>", args[0])
		}
		x, err1 := strconv.Atoi(args[1])
		y, err2 := strconv.Atoi(args[2])
		if err1 != nil || err2 != nil {
			return fmt.Errorf("坐标必须是整数")
		}
		if args[0] == "move" {
			return svc.Move(ctx, x, y)
		}
		return svc.Click(ctx, x, y)
	case "type":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo computeruse type <文本>")
		}
		return svc.Type(ctx, strings.Join(args[1:], " "))
	case "key":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo computeruse key <按键/组合>")
		}
		return svc.Key(ctx, args[1])
	default:
		return usage()
	}
}

func usage() error {
	return fmt.Errorf("用法: chatgo computeruse <status | screenshot [目录] | move <x> <y> | click <x> <y> | type <文本> | key <组合>>")
}
