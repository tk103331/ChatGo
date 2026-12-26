package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	mcore "chatgo/internal/ui/uikit"
	"chatgo/internal/voice"
)

func (cw *ChatWindow) voiceService() *voice.Service {
	if cw.voice == nil {
		cw.voice = voice.FromConfig(cw.cfg)
	}
	return cw.voice
}

// speakMessage reads a message aloud in the background; clicking again (or
// speaking another message) cancels the previous speech.
func (cw *ChatWindow) speakMessage(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if cw.ttsCancel != nil {
		cw.ttsCancel()
		cw.ttsCancel = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cw.ttsCancel = cancel
	svc := cw.voiceService()
	cw.toast("正在朗读…", mcore.SeverityInfo)
	go func() {
		err := svc.Speak(ctx, text)
		cw.postMain(func() {
			if cw.ttsCancel != nil {
				cw.ttsCancel = nil
			}
			cancel()
			if err != nil && ctx.Err() == nil {
				cw.toast("朗读失败："+err.Error(), mcore.SeverityWarning)
			}
		})
	}()
}

// voiceTool is the builtin `voice` tool (speak / transcribe).
func (cw *ChatWindow) voiceTool() func(context.Context, string) (string, error) {
	return func(ctx context.Context, args string) (string, error) {
		var in struct {
			Action string `json:"action"`
			Text   string `json:"text"`
			Path   string `json:"path"`
		}
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return "", fmt.Errorf("参数解析失败: %w", err)
		}
		svc := cw.voiceService()
		switch strings.ToLower(strings.TrimSpace(in.Action)) {
		case "speak":
			if strings.TrimSpace(in.Text) == "" {
				return "", fmt.Errorf("缺少必填参数 text")
			}
			if err := svc.Speak(ctx, in.Text); err != nil {
				return "", err
			}
			return "已朗读", nil
		case "transcribe":
			if strings.TrimSpace(in.Path) == "" {
				return "", fmt.Errorf("缺少必填参数 path")
			}
			text, err := svc.Transcribe(ctx, in.Path)
			if err != nil {
				return "", err
			}
			return text, nil
		default:
			return "", fmt.Errorf("未知 action %q（应为 speak/transcribe）", in.Action)
		}
	}
}
