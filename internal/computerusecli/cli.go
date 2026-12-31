// Package computerusecli implements `chatgo computeruse <action>`.
package computerusecli

import (
	"context"
	"encoding/json"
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
		out, _ := json.MarshalIndent(svc.Info(), "", "  ")
		fmt.Println(string(out))
		return nil
	case "permissions":
		info := svc.Info()
		if len(args) > 1 && args[1] == "--request" {
			info = svc.RequestPermissions()
		}
		out, _ := json.MarshalIndent(map[string]any{
			"accessibility": info["accessibility"], "screen_recording": info["screen_recording"],
			"secure_input": info["secure_input"],
		}, "", "  ")
		fmt.Println(string(out))
		return nil
	case "stop":
		if err := svc.Stop(); err != nil {
			return err
		}
		fmt.Println("已紧急停止 Computer Use")
		return nil
	case "resume":
		if err := svc.Resume(); err != nil {
			return err
		}
		fmt.Println("已恢复 Computer Use")
		return nil
	case "letgo":
		if err := svc.LetGo(); err != nil {
			return err
		}
		fmt.Println("已释放所有按住的键盘与鼠标按键")
		return nil
	case "displays":
		out, _ := json.MarshalIndent(svc.Displays(), "", "  ")
		fmt.Println(string(out))
		return nil
	case "ax-snapshot":
		text, err := svc.AXSnapshot(ctx)
		if err != nil {
			return err
		}
		fmt.Println(text)
		return nil
	case "activate":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo computeruse activate <应用名称>")
		}
		return svc.Activate(ctx, strings.Join(args[1:], " "))
	case "screenshot":
		dir := ""
		display := ""
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--display", "-d":
				if i+1 < len(args) {
					display = args[i+1]
					i++
				}
			default:
				if strings.HasPrefix(args[i], "--display=") {
					display = strings.TrimPrefix(args[i], "--display=")
				} else if dir == "" {
					dir = args[i]
				}
			}
		}
		res, err := svc.ScreenshotForDisplay(ctx, dir, display)
		if err != nil {
			return err
		}
		fmt.Println(res.Path)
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
	case "windows":
		list, err := svc.Windows(ctx)
		if err != nil {
			return err
		}
		for _, w := range list {
			if w.Display > 0 {
				fmt.Printf("%s — %s [屏幕 #%d]\n", w.App, w.Title, w.Display)
			} else {
				fmt.Printf("%s — %s\n", w.App, w.Title)
			}
		}
		return nil
	case "active-window":
		info, err := svc.ActiveWindow(ctx)
		if err != nil {
			return err
		}
		if info.Display > 0 {
			fmt.Printf("%s — %s [屏幕 #%d]\n", info.App, info.Title, info.Display)
		} else {
			fmt.Printf("%s — %s\n", info.App, info.Title)
		}
		return nil
	case "rightclick", "doubleclick":
		if len(args) < 3 {
			return fmt.Errorf("用法: chatgo computeruse %s <x> <y>", args[0])
		}
		x, err1 := strconv.Atoi(args[1])
		y, err2 := strconv.Atoi(args[2])
		if err1 != nil || err2 != nil {
			return fmt.Errorf("坐标必须是整数")
		}
		if args[0] == "rightclick" {
			return svc.RightClick(ctx, x, y)
		}
		return svc.DoubleClick(ctx, x, y)
	case "drag":
		if len(args) < 5 {
			return fmt.Errorf("用法: chatgo computeruse drag <x1> <y1> <x2> <y2>")
		}
		nums := make([]int, 4)
		for i := 0; i < 4; i++ {
			n, err := strconv.Atoi(args[i+1])
			if err != nil {
				return fmt.Errorf("坐标必须是整数")
			}
			nums[i] = n
		}
		return svc.Drag(ctx, nums[0], nums[1], nums[2], nums[3])
	case "scroll":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo computeruse scroll <delta>")
		}
		delta, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("滚动量必须是整数")
		}
		return svc.Scroll(ctx, delta)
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
	return fmt.Errorf("用法: chatgo computeruse <status | permissions [--request] | stop | resume | letgo | displays | screenshot [--display <序号|ID|名称|all|cursor|active|left|right>] [目录] | windows | active-window | activate <应用> | move <x> <y> | click <x> <y> | rightclick <x> <y> | doubleclick <x> <y> | drag <x1> <y1> <x2> <y2> | scroll <delta> | type <文本> | key <组合>>")
}
