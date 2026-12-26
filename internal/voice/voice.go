// Package voice provides text-to-speech and speech-to-text through either
// the operating system's built-in commands or an OpenAI-compatible audio
// endpoint (a configured provider).
package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/netx"
)

// Service speaks and transcribes using the resolved configuration.
type Service struct {
	TTSProvider string // "system" or provider name
	TTSModel    string
	TTSVoice    string
	TTSBaseURL  string
	TTSAPIKey   string
	STTProvider string // "whisper" or provider name
	STTModel    string
	STTBaseURL  string
	STTAPIKey   string
	WhisperCmd  string
	HTTP        *http.Client
	// Run runs an external command (injectable in tests). Nil uses exec.CommandContext.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// PlayFile plays an audio file on desktop platforms (injectable).
	PlayFile func(ctx context.Context, path string) error
}

// FromConfig resolves provider references from cfg.
func FromConfig(cfg *config.Config) *Service {
	s := &Service{
		TTSProvider: "system",
		STTProvider: "whisper",
		WhisperCmd:  "whisper",
		HTTP:        &http.Client{Timeout: 120 * time.Second},
	}
	if cfg == nil {
		return s
	}
	v := cfg.Voice
	resolve := func(name string) config.Provider {
		for _, p := range cfg.Providers {
			if p.Name == name {
				return p
			}
		}
		return config.Provider{}
	}
	if name := strings.TrimSpace(v.TTSProvider); name != "" {
		s.TTSProvider = name
		if name != "system" {
			p := resolve(name)
			s.TTSBaseURL = strings.TrimRight(p.BaseURL, "/")
			s.TTSAPIKey = p.APIKey
			s.TTSModel = firstNonEmpty(v.TTSModel, p.Model)
		}
	}
	if s.TTSModel == "" {
		s.TTSModel = v.TTSModel
	}
	s.TTSVoice = v.TTSVoice
	if name := strings.TrimSpace(v.STTProvider); name != "" {
		s.STTProvider = name
		if name != "whisper" && name != "system" {
			p := resolve(name)
			s.STTBaseURL = strings.TrimRight(p.BaseURL, "/")
			s.STTAPIKey = p.APIKey
			s.STTModel = firstNonEmpty(v.STTModel, p.Model)
		}
	}
	if s.STTModel == "" {
		s.STTModel = v.STTModel
	}
	if strings.TrimSpace(v.WhisperCommand) != "" {
		s.WhisperCmd = v.WhisperCommand
	}
	return s
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func (s *Service) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if s.Run != nil {
		return s.Run(ctx, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.CombinedOutput()
}

func (s *Service) play(ctx context.Context, path string) error {
	if s.PlayFile != nil {
		return s.PlayFile(ctx, path)
	}
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name, args = "afplay", []string{path}
	case "windows":
		name = "powershell"
		args = []string{"-NoProfile", "-Command", `(New-Object Media.SoundPlayer "` + path + `").PlaySync()`}
	default:
		for _, cand := range [][]string{{"paplay", path}, {"ffplay", "-nodisp", "-autoexit", path}, {"mpg123", "-q", path}} {
			if _, err := exec.LookPath(cand[0]); err == nil {
				name, args = cand[0], cand[1:]
				break
			}
		}
		if name == "" {
			return fmt.Errorf("未找到音频播放器（paplay/ffplay/mpg123），音频已保存到 %s", path)
		}
	}
	_, err := s.run(ctx, name, args...)
	return err
}

// Speak converts text to speech and plays it (or runs the system TTS).
func (s *Service) Speak(ctx context.Context, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("朗读内容为空")
	}
	if s.TTSProvider == "" || s.TTSProvider == "system" {
		return s.speakSystem(ctx, text)
	}
	return s.speakHTTP(ctx, text)
}

func (s *Service) speakSystem(ctx context.Context, text string) error {
	if r := []rune(text); len(r) > 4000 {
		text = string(r[:4000])
	}
	switch runtime.GOOS {
	case "darwin":
		args := []string{}
		if strings.TrimSpace(s.TTSVoice) != "" {
			args = append(args, "-v", s.TTSVoice)
		}
		args = append(args, text)
		_, err := s.run(ctx, "say", args...)
		return err
	case "linux":
		bin := ""
		for _, cand := range []string{"espeak-ng", "espeak", "spd-say"} {
			if _, err := exec.LookPath(cand); err == nil {
				bin = cand
				break
			}
		}
		if bin == "" {
			return errors.New("未找到系统 TTS（espeak-ng/espeak/spd-say）")
		}
		_, err := s.run(ctx, bin, text)
		return err
	case "windows":
		script := `Add-Type -AssemblyName System.Speech; $s = New-Object System.Speech.Synthesis.SpeechSynthesizer; $s.Speak([Console]::In.ReadToEnd())`
		cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", script)
		cmd.Stdin = strings.NewReader(text)
		if s.Run != nil {
			_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
			return err
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("系统朗读失败: %v %s", err, out)
		}
		return nil
	default:
		return fmt.Errorf("当前平台不支持系统朗读")
	}
}

func (s *Service) speakHTTP(ctx context.Context, text string) error {
	if s.TTSBaseURL == "" {
		return errors.New("TTS 提供方缺少 base_url")
	}
	model := s.TTSModel
	if model == "" {
		model = "tts-1"
	}
	voiceName := s.TTSVoice
	if voiceName == "" {
		voiceName = "alloy"
	}
	payload, _ := json.Marshal(map[string]any{
		"model": model, "voice": voiceName, "input": text, "response_format": "mp3",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.TTSBaseURL+"/audio/speech", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.TTSAPIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.TTSAPIKey)
	}
	hc := s.HTTP
	if hc == nil {
		hc = netx.Client(120 * time.Second)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("TTS 请求失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	tmp, err := os.CreateTemp("", "chatgo-tts-*.mp3")
	if err != nil {
		return err
	}
	path := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	_ = tmp.Close()
	defer os.Remove(path)
	return s.play(ctx, path)
}

// Transcribe converts an audio file into text.
func (s *Service) Transcribe(ctx context.Context, path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("缺少音频文件路径")
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("读取音频文件失败: %w", err)
	}
	if s.STTProvider == "" || s.STTProvider == "whisper" {
		return s.transcribeWhisper(ctx, path)
	}
	return s.transcribeHTTP(ctx, path)
}

func (s *Service) transcribeWhisper(ctx context.Context, path string) (string, error) {
	cmd := s.WhisperCmd
	if cmd == "" {
		cmd = "whisper"
	}
	if _, err := exec.LookPath(cmd); err != nil && s.Run == nil {
		return "", errors.New("未找到 whisper 命令：请安装 whisper 或在 voice.stt_provider 配置 OpenAI 兼容服务")
	}
	dir, err := os.MkdirTemp("", "chatgo-stt-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	if _, err := s.run(ctx, cmd, path, "--output_format", "txt", "--output_dir", dir); err != nil {
		return "", fmt.Errorf("whisper 转写失败: %w", err)
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	data, err := os.ReadFile(filepath.Join(dir, base+".txt"))
	if err != nil {
		return "", fmt.Errorf("读取 whisper 输出失败: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

func (s *Service) transcribeHTTP(ctx context.Context, path string) (string, error) {
	if s.STTBaseURL == "" {
		return "", errors.New("STT 提供方缺少 base_url")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", filepath.Base(path))
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(part, f); err != nil {
		return "", err
	}
	model := s.STTModel
	if model == "" {
		model = "whisper-1"
	}
	_ = mw.WriteField("model", model)
	_ = mw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.STTBaseURL+"/audio/transcriptions", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if s.STTAPIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.STTAPIKey)
	}
	hc := s.HTTP
	if hc == nil {
		hc = netx.Client(120 * time.Second)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("STT 请求失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("解析转写结果失败: %w", err)
	}
	return strings.TrimSpace(out.Text), nil
}
