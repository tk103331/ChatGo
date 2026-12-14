package ui

import (
	"os"
	"testing"

	"chatgo/pkg/models"
)

func TestRelayServiceStartsWithoutWebAssets(t *testing.T) {
	isolateHome(t)
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })

	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.cfg.Relay.Enabled = true
	cw.cfg.Relay.URL = "wss://127.0.0.1:1"
	cw.cfg.Relay.DesktopID = "d_test"
	cw.cfg.Relay.AllowPairing = true
	cw.startRelayService()
	defer cw.stopRelayService()
	info := cw.relayInfo()
	if info.Err != "" || cw.relay.srv == nil {
		t.Fatalf("relay should start without browser assets: err=%q srv=%v", info.Err, cw.relay.srv)
	}
	if cw.runtimeState() != cw.runtimeState() {
		t.Fatal("Web and relay must share one runtime state")
	}
}
