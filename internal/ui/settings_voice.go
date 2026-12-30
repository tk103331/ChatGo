package ui

import (
	"context"
	"strings"
	"time"

	cagent "github.com/ELY-Open-Source/CrychicUI/agent"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// voiceTab configures text-to-speech and speech-to-text backends.
func (cw *ChatWindow) voiceTab(c *mgo.Context) {
	if cw.cfg == nil {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	v := &cw.cfg.Voice
	if strings.TrimSpace(v.TTSProvider) == "" {
		v.TTSProvider = "system"
	}
	if strings.TrimSpace(v.STTProvider) == "" {
		v.STTProvider = "whisper"
	}
	save := func() {
		_ = config.SaveConfig(cw.cfg)
		cw.voice = nil
	}
	providerNames := make([]string, 0, len(cw.cfg.Providers))
	for _, p := range cw.cfg.Providers {
		providerNames = append(providerNames, p.Name)
	}
	ttsOptions := []kit.SelectOption[string]{{Value: "system", Label: "系统 TTS"}}
	for _, name := range providerNames {
		ttsOptions = append(ttsOptions, kit.SelectOption[string]{
			Value: name, Label: name + " · OpenAI 兼容 /audio/speech",
		})
	}
	if !hasStringOption(ttsOptions, v.TTSProvider) {
		ttsOptions = append(ttsOptions, kit.SelectOption[string]{Value: v.TTSProvider, Label: v.TTSProvider + "（当前）"})
	}
	sttOptions := []kit.SelectOption[string]{{Value: "whisper", Label: "本地 Whisper 命令"}}
	for _, name := range providerNames {
		sttOptions = append(sttOptions, kit.SelectOption[string]{
			Value: name, Label: name + " · OpenAI 兼容 /audio/transcriptions",
		})
	}
	if !hasStringOption(sttOptions, v.STTProvider) {
		sttOptions = append(sttOptions, kit.SelectOption[string]{Value: v.STTProvider, Label: v.STTProvider + "（当前）"})
	}
	settingsScroll(c, func() {
		settingsGroup(c, "voice:preview", "语音引擎", "实时朗读与语音转写状态概览。", func() {
			level := 0.22
			statusText := "语音引擎就绪 · TTS: " + v.TTSProvider + " · STT: " + v.STTProvider
			if cw.ttsCancel != nil {
				level = 0.72
				statusText = "正在朗读回复…"
			}
			mgo.Row(c).FillWidth().Gap(u * 3).AlignItems(mgo.Center).Children(func() {
				cagent.VoiceOrb(c, level, cagent.VoiceOrbOptions{Label: "语音状态"})
				mgo.Column(c).Grow(1).MinWidth(0).Gap(u).Children(func() {
					mgo.Text(c, statusText).FontWeight(600)
					mgo.Text(c, "在消息操作栏点击朗读图标即可播报回复，下方可自由切换系统内置或 OpenAI 兼容语音服务。").
						FontSize(small).TextColor(k.TextMuted)
				})
			})
		})

		settingsGroup(c, "voice:tts", "朗读（TTS）",
			"把回复读出声。可选系统朗读，或任意已配置的 OpenAI 兼容 Provider 的 /audio/speech。",
			func() {
				if r := kit.Select(c, &v.TTSProvider, ttsOptions, kit.SelectOptions{
					Label: "TTS Provider", Placeholder: "选择朗读方式",
				}); r.Changed() {
					save()
				}
				kit.TextInput(c, &v.TTSModel, kit.TextInputOptions{Label: "TTS 模型（可选）", Placeholder: "TTS 模型（可选），例如 tts-1 / gpt-4o-mini-tts"})
				kit.TextInput(c, &v.TTSVoice, kit.TextInputOptions{Label: "音色（可选）", Placeholder: "TTS 音色（可选），例如 alloy 或系统语音名"})
				if kit.Button(c, "保存 TTS 设置", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("save")}).Clicked() {
					save()
					cw.toast("语音设置已保存", mcore.SeveritySuccess)
				}
			})

		settingsGroup(c, "voice:stt", "转写（STT）",
			"把音频文件转成文字。默认调用本地 whisper 命令，也可以走 Provider 的 /audio/transcriptions。",
			func() {
				if r := kit.Select(c, &v.STTProvider, sttOptions, kit.SelectOptions{
					Label: "STT Provider", Placeholder: "选择转写方式",
				}); r.Changed() {
					save()
				}
				kit.TextInput(c, &v.STTModel, kit.TextInputOptions{Label: "STT 模型（可选）", Placeholder: "STT 模型（可选），例如 whisper-1"})
				kit.TextInput(c, &v.WhisperCommand, kit.TextInputOptions{Label: "Whisper 命令", Placeholder: "Whisper 命令，默认 whisper"})
				mgo.Row(c).Gap(u).AlignItems(mgo.Center).Wrap().Children(func() {
					if kit.Button(c, "保存 STT 设置", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("save")}).Clicked() {
						save()
						cw.toast("语音设置已保存", mcore.SeveritySuccess)
					}
					if kit.Button(c, "测试朗读", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("play")}).Clicked() {
						cw.askInput("测试朗读", "要朗读的文本", "你好，我是 ChatGo", func(text string) {
							if strings.TrimSpace(text) == "" {
								return
							}
							go func() {
								ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
								defer cancel()
								err := cw.voiceService().Speak(ctx, text)
								cw.postMain(func() {
									if err != nil {
										cw.toast("朗读失败："+err.Error(), mcore.SeverityError)
									} else {
										cw.toast("朗读完成", mcore.SeveritySuccess)
									}
								})
							}()
						})
					}
				})
				mgo.Text(c, "命令行也可以直接使用：chatgo voice speak \"文本\" 与 chatgo voice transcribe <音频文件>。").
					FontSize(small).TextColor(k.TextMuted)
			})
	})
}

func hasStringOption(opts []kit.SelectOption[string], value string) bool {
	for _, o := range opts {
		if o.Value == value {
			return true
		}
	}
	return false
}
