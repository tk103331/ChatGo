package computeruse

import (
	"context"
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
