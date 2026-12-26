// Package browsercli implements `chatgo browser status|open|snapshot|click|
// type|screenshot` by calling the local browser relay hub.
package browsercli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"chatgo/internal/browserrelay"
)

// Run handles one `chatgo browser` invocation.
func Run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	action := args[0]
	rest := args[1:]
	params := map[string]any{}
	switch action {
	case "status":
	case "open":
		if len(rest) < 1 {
			return fmt.Errorf("用法: chatgo browser open <url>")
		}
		params["url"] = rest[0]
	case "snapshot", "screenshot":
		params["format"] = "png"
		if action == "snapshot" {
			delete(params, "format")
		}
	case "click":
		if len(rest) < 1 {
			return fmt.Errorf("用法: chatgo browser click <ref> [--tab N]")
		}
		params["ref"] = rest[0]
		rest = rest[1:]
	case "type":
		if len(rest) < 2 {
			return fmt.Errorf("用法: chatgo browser type <ref> <text> [--enter] [--tab N]")
		}
		params["ref"] = rest[0]
		params["text"] = rest[1]
		rest = rest[2:]
	default:
		return usage()
	}
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case "--tab":
			if i+1 < len(rest) {
				if n, err := strconv.Atoi(rest[i+1]); err == nil {
					params["tabId"] = n
				}
				i++
			}
		case "--enter":
			params["enter"] = true
		case "--format":
			if i+1 < len(rest) {
				params["format"] = rest[i+1]
				i++
			}
		}
	}
	return execRemote(action, params)
}

func usage() error {
	return fmt.Errorf("用法: chatgo browser <status | open <url> | snapshot [--tab N] | click <ref> [--tab N] | type <ref> <text> [--enter] [--tab N] | screenshot [--tab N] [--format png|jpeg]>")
}

func execRemote(action string, params map[string]any) error {
	path, err := browserrelay.InfoPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("浏览器中继未运行：请先在 config.yaml 启用 browser_relay.enabled 并重启 ChatGo")
	}
	var info browserrelay.Info
	if err := json.Unmarshal(data, &info); err != nil {
		return fmt.Errorf("读取浏览器中继信息失败: %w", err)
	}
	body, _ := json.Marshal(map[string]any{"action": action, "params": params})
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(info.URL, "/")+"/browser/exec", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+info.Token)
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("连接浏览器中继失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		OK    bool            `json:"ok"`
		Error string          `json:"error"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("中继返回异常: %s", string(raw))
	}
	if !out.OK {
		return fmt.Errorf("%s", out.Error)
	}
	// Pretty-print data when it is a JSON object, otherwise print raw text.
	var pretty any
	if json.Unmarshal(out.Data, &pretty) == nil {
		b, _ := json.MarshalIndent(pretty, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	fmt.Println(string(out.Data))
	return nil
}
