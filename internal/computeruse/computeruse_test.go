package computeruse

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestActionsUsePlatformCommands(t *testing.T) {
	var calls [][]string
	svc := &Service{Run: func(ctx context.Context, name string, args ...string) (string, error) {
		calls = append(calls, append([]string{name}, args...))
		return "", nil
	}}
	if err := svc.Click(context.Background(), 10, 20); err != nil {
		t.Fatal(err)
	}
	if err := svc.Type(context.Background(), "hello"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Key(context.Background(), "cmd+c"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 {
		t.Fatalf("calls = %v", calls)
	}
	// On macOS the commands are cliclick/osascript; elsewhere xdotool. At
	// minimum each call must carry the coordinates/key/text.
	all := ""
	for _, c := range calls {
		all += strings.Join(c, " ") + "\n"
	}
	if !strings.Contains(all, "10") || !strings.Contains(all, "hello") || !strings.Contains(strings.ToLower(all), "c") {
		t.Fatalf("command arguments missing: %s", all)
	}
}

func TestAuditAndRateLimit(t *testing.T) {
	audit := t.TempDir() + "/audit.log"
	svc := &Service{MaxPerMinute: 2, AuditPath: audit, Run: func(ctx context.Context, name string, args ...string) (string, error) {
		return "ok", nil
	}}
	if err := svc.Click(context.Background(), 1, 2); err != nil {
		t.Fatal(err)
	}
	if err := svc.Type(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Key(context.Background(), "enter"); err == nil {
		t.Fatal("third action in a minute should be rate limited")
	}
	data, err := os.ReadFile(audit)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "\n") < 2 || !strings.Contains(string(data), `"action":"click"`) {
		t.Fatalf("audit log = %s", data)
	}
	info, err := svc.ActiveWindow(context.Background())
	_ = info
	_ = err
}

func TestEmergencyStopFlagsActions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	svc := &Service{Run: func(ctx context.Context, name string, args ...string) (string, error) {
		return "", nil
	}}
	if svc.IsStopped() {
		t.Fatal("should not start stopped")
	}
	if err := svc.Stop(); err != nil {
		t.Fatal(err)
	}
	if !svc.IsStopped() {
		t.Fatal("stop not persisted")
	}
	if err := svc.Click(context.Background(), 1, 2); err == nil || !strings.Contains(err.Error(), "紧急停止") {
		t.Fatalf("click during stop = %v", err)
	}
	if info := svc.Info(); info["stopped"] != true {
		t.Fatalf("status stopped = %v", info["stopped"])
	}
	if err := svc.Resume(); err != nil {
		t.Fatal(err)
	}
	if err := svc.Click(context.Background(), 1, 2); err != nil {
		t.Fatalf("click after resume: %v", err)
	}
}
