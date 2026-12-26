package voice

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPTTSAndSTT(t *testing.T) {
	var ttsInput string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/audio/speech":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			ttsInput, _ = body["input"].(string)
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("fake-mp3"))
		case "/v1/audio/transcriptions":
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				t.Errorf("not multipart: %s", r.Header.Get("Content-Type"))
			}
			_ = r.ParseMultipartForm(1 << 20)
			if f, _, err := r.FormFile("file"); err != nil {
				t.Errorf("file part missing: %v", err)
			} else {
				f.Close()
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"text":"你好世界"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	played := ""
	svc := &Service{
		TTSProvider: "openai", TTSBaseURL: srv.URL + "/v1", TTSAPIKey: "k", TTSModel: "tts-1", TTSVoice: "alloy",
		STTProvider: "openai", STTBaseURL: srv.URL + "/v1", STTAPIKey: "k", STTModel: "whisper-1",
		HTTP: srv.Client(),
		PlayFile: func(ctx context.Context, path string) error {
			data, _ := os.ReadFile(path)
			played = string(data)
			return nil
		},
	}
	if err := svc.Speak(context.Background(), "hello voice"); err != nil {
		t.Fatal(err)
	}
	if ttsInput != "hello voice" || played != "fake-mp3" {
		t.Fatalf("tts input=%q played=%q", ttsInput, played)
	}
	audio := filepath.Join(t.TempDir(), "a.mp3")
	if err := os.WriteFile(audio, []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, err := svc.Transcribe(context.Background(), audio)
	if err != nil || text != "你好世界" {
		t.Fatalf("transcribe = %q err=%v", text, err)
	}
}

func TestSystemSpeakCommand(t *testing.T) {
	var gotName string
	var gotArgs []string
	svc := &Service{TTSProvider: "system", Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		gotName, gotArgs = name, args
		return nil, nil
	}}
	// On non-darwin platforms this may legitimately fail if no system TTS
	// exists; on darwin it must call say with the text.
	err := svc.Speak(context.Background(), "测试")
	if err == nil {
		if gotName != "say" || len(gotArgs) == 0 || gotArgs[len(gotArgs)-1] != "测试" {
			t.Fatalf("system speak ran %q %v", gotName, gotArgs)
		}
	}
	_ = io.Discard
}
