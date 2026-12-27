package remotehost

import (
	"context"
	"strings"
	"testing"

	"chatgo/internal/config"
)

func TestRemoteHostCommandConstruction(t *testing.T) {
	var gotName string
	var gotArgs []string
	svc := New([]config.RemoteHost{{Name: "vps", Host: "10.0.0.2", User: "dev", Port: 2222, IdentityFile: "/k", Workdir: "/srv/app"}})
	svc.Run = func(ctx context.Context, name string, args ...string) (string, error) {
		gotName, gotArgs = name, args
		return "ok\n", nil
	}
	out, err := svc.Exec(context.Background(), "vps", "ls -la")
	if err != nil || out != "ok\n" {
		t.Fatalf("exec = %q %v", out, err)
	}
	line := gotName + " " + strings.Join(gotArgs, " ")
	for _, want := range []string{"ssh", "-p 2222", "-i /k", "dev@10.0.0.2", "cd '/srv/app' && ls -la"} {
		if !strings.Contains(line, want) {
			t.Fatalf("ssh command missing %q: %s", want, line)
		}
	}
	if _, err := svc.Exec(context.Background(), "missing", "ls"); err == nil {
		t.Fatal("unknown host should fail")
	}
	if _, err := svc.Upload(context.Background(), "vps", "/tmp/a", "/tmp/b"); err != nil {
		t.Fatal(err)
	}
	if gotName != "scp" || gotArgs[len(gotArgs)-1] != "dev@10.0.0.2:/tmp/b" {
		t.Fatalf("scp args = %v", gotArgs)
	}
}
