package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
)

func probeTestServer(t *testing.T) (*httptest.Server, <-chan string, <-chan struct{}) {
	t.Helper()
	requested := make(chan string, 16)
	slowDone := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode probe request: %v", err)
		}
		requested <- req.Model
		if req.Model == "slow" {
			<-r.Context().Done()
			slowDone <- struct{}{}
			return
		}
		content := "pong"
		if req.Model == "bad" {
			content = ""
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"p","object":"chat.completion","created":1,"model":%q,"choices":[{"index":0,"message":{"role":"assistant","content":%q},"finish_reason":"stop"}]}`, req.Model, content)
	}))
	t.Cleanup(srv.Close)
	return srv, requested, slowDone
}

func waitProbeIdle(t *testing.T, cw *ChatWindow, q *mainQueue) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if q != nil {
			q.drain()
		}
		if !cw.settings.prov.testing {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("timed out waiting for model probe")
}

func TestProviderFilteredPagesAndFailedRetry(t *testing.T) {
	isolateHome(t)
	srv, requested, _ := probeTestServer(t)
	cw := testWindow()
	q := installQueue(t, cw)
	models := []string{"good"}
	for i := 0; i < modelPageSize-1; i++ {
		models = append(models, fmt.Sprintf("other-%d", i))
	}
	models = append(models, "bad", "final-model")
	cw.cfg.Providers = []config.Provider{{Name: "Local", Type: config.ProviderTypeOpenAI, APIKey: "k", BaseURL: srv.URL, Model: "good", Models: models, Enabled: true}}
	cw.openProviderSettings(0)
	f := &cw.settings.prov
	tr := mgo.NewTester(cw.view, 1100, 920)
	settleUI(tr)
	if tr.HasText("final-model") {
		t.Fatal("rendered beyond page")
	}
	if err := tr.Click("下一页模型"); err != nil {
		t.Fatalf("%v %v", err, tr.Texts())
	}
	settleUI(tr)
	if !tr.HasText("final-model") || f.modelPage != 1 {
		t.Fatalf("second page missing %v", tr.Texts())
	}
	if err := tr.Click("搜索已配置模型"); err != nil {
		t.Fatal(err)
	}
	tr.Type("FINAL model")
	settleUI(tr)
	if !tr.HasText("final-model") || f.modelPage != 0 || len(f.matchingModels()) != 1 {
		t.Fatalf("filter=%q %v", f.modelQuery, tr.Texts())
	}
	if err := tr.Click("设为首选"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if cw.cfg.Providers[0].Model != "final-model" {
		t.Fatal("preferred model was set using page index")
	}
	f.modelQuery = ""
	f.probeResults = map[string]modelProbe{"bad": {err: "failed"}, "good": {ok: true}}
	settleUI(tr)
	if err := tr.Click("只看失败 (1)"); err != nil {
		t.Fatalf("%v %v", err, tr.Texts())
	}
	settleUI(tr)
	if !f.failedOnly || !tr.HasText("bad") || len(f.matchingModels()) != 1 {
		t.Fatalf("wrong failures %v", tr.Texts())
	}
	if err := tr.Click("重试全部失败项"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	waitProbeIdle(t, cw, q)
	if len(requested) != 1 || <-requested != "bad" || !f.probeResults["good"].ok || f.probeResults["bad"].ok {
		t.Fatalf("wrong retry set %+v", f.probeResults)
	}
}

func TestProviderProbeSingleModelAndStop(t *testing.T) {
	isolateHome(t)
	srv, requested, slowDone := probeTestServer(t)
	cw := testWindow()
	q := installQueue(t, cw)
	cw.cfg.Providers = []config.Provider{{
		Name: "Local", Type: config.ProviderTypeOpenAI, APIKey: "k", BaseURL: srv.URL,
		Model: "good", Models: []string{"good", "slow", "bad"}, Enabled: true,
	}}
	cw.openProviderSettings(0)
	f := &cw.settings.prov

	cw.testProviderModel("good")
	select {
	case got := <-requested:
		if got != "good" {
			t.Fatalf("single model test requested %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("single model test sent no request")
	}
	waitProbeIdle(t, cw, q)
	if !f.probeResults["good"].ok {
		t.Fatalf("good model result = %+v", f.probeResults["good"])
	}
	if _, exists := f.probeResults["slow"]; exists {
		t.Fatal("single model test also touched slow model")
	}
	select {
	case extra := <-requested:
		t.Fatalf("single model test sent an extra request for %q", extra)
	default:
	}

	cw.testProvider()
	for _, want := range []string{"good", "slow"} {
		select {
		case got := <-requested:
			if got != want {
				t.Fatalf("full test requested %q, want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("full test sent no request for %q", want)
		}
	}
	q.drain()
	if !f.testing || !f.probePending["slow"] || !f.probeResults["good"].ok {
		t.Fatalf("progress state = testing:%v pending:%v results:%+v", f.testing, f.probePending, f.probeResults)
	}
	cw.stopProviderProbe()
	if f.testing || len(f.probePending) != 0 || !f.probeResults["good"].ok {
		t.Fatalf("stop lost completed work or left testing active: %+v", f)
	}
	select {
	case <-slowDone:
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not cancel the in-flight model request")
	}
	q.drain()
	if f.testing || !f.probeResults["good"].ok {
		t.Fatal("stale probe callback changed the form after stop")
	}
}

func TestProviderProbeRendersResultsAndStopControl(t *testing.T) {
	isolateHome(t)
	srv, requested, slowDone := probeTestServer(t)
	cw := testWindow()
	q := installQueue(t, cw)
	cw.cfg.Providers = []config.Provider{{
		Name: "Local", Type: config.ProviderTypeOpenAI, APIKey: "k", BaseURL: srv.URL,
		Model: "good", Models: []string{"good", "slow"}, Enabled: true,
	}}
	cw.openProviderSettings(0)
	cw.section = sectionSettings
	tr := mgo.NewTester(cw.view, 1100, 760)
	for range 5 {
		tr.Frame()
	}
	cw.testProvider()
	select {
	case got := <-requested:
		if got != "good" {
			t.Fatalf("first request = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("probe did not send a request")
	}
	select {
	case <-requested:
	case <-time.After(2 * time.Second):
		t.Fatal("probe did not advance to the second model")
	}
	q.drain()
	for range 3 {
		tr.Frame()
	}
	if !tr.HasText("停止测试") || !tr.HasText("测试中 1 / 2") {
		t.Fatalf("running probe lacks progress controls: %v", tr.Texts())
	}
	if err := tr.Click("停止测试"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tr.Frame()
	}
	if cw.settings.prov.testing || !tr.HasText("测试模型") || !cw.settings.prov.probeResults["good"].ok {
		t.Fatalf("stop button did not restore the form: %v", tr.Texts())
	}
	select {
	case <-slowDone:
	case <-time.After(2 * time.Second):
		t.Fatal("stopping the probe did not cancel the HTTP request")
	}
}
