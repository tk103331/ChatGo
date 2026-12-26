// Package voicecli implements `chatgo voice speak <text>` and
// `chatgo voice transcribe <file>`.
package voicecli

import (
	"context"
	"fmt"
	"strings"

	"chatgo/internal/config"
	"chatgo/internal/voice"
)

// Run handles one `chatgo voice` invocation.
func Run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	svc := voice.FromConfig(cfg)
	switch args[0] {
	case "speak":
		text := strings.TrimSpace(strings.Join(args[1:], " "))
		if text == "" {
			return fmt.Errorf("用法: chatgo voice speak <文本>")
		}
		if err := svc.Speak(context.Background(), text); err != nil {
			return err
		}
		return nil
	case "transcribe":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo voice transcribe <音频文件>")
		}
		text, err := svc.Transcribe(context.Background(), args[1])
		if err != nil {
			return err
		}
		fmt.Println(text)
		return nil
	default:
		return usage()
	}
}

func usage() error {
	return fmt.Errorf("用法: chatgo voice <speak <文本> | transcribe <音频文件>>")
}
