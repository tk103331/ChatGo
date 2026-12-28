package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"chatgo/internal/config"
	"chatgo/internal/mcp"
	mgo "github.com/egoist/mygo/ui"
)

func TestManagementAgentSearchCopyAndUse(t *testing.T) {
	isolateHome(t)
	w := testWindow()
	w.section = sectionAgent
	w.cfg.Agents = []config.AgentDef{{Name: "Writer"}, {Name: "Reviewer", Mode: "agent", Models: []string{"OpenAI::gpt-4"}, Skills: []string{"audit"}, BuiltinTools: []string{"read_file"}}, {Name: "Reviewer 副本"}}
	w.create.draft = "待处理"
	tr := mgo.NewTester(w.view, 720, 520)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyF)
	settleUI(tr)
	tr.Type("AUDIT gpt-4")
	settleUI(tr)
	if !tr.HasText("Reviewer") || tr.HasText("Writer") {
		t.Fatal(tr.Texts())
	}
	if err := tr.Click("复制"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if !w.agentEditorOpen || w.agentForm.editing != -1 || w.agentForm.name != "Reviewer 副本 2" {
		t.Fatalf("unexpected copy %+v", w.agentForm)
	}
	w.agentForm.skills[0] = "changed"
	if w.cfg.Agents[1].Skills[0] != "audit" {
		t.Fatal("copy changed original")
	}
	w.agentForm.name = " Writer "
	if w.saveAgent() {
		t.Fatal("duplicate name accepted")
	}
	w.agentEditorOpen = false
	settleUI(tr)
	if err := tr.Click("使用"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if w.section != sectionChat || w.create.agent != "agent:Reviewer" || w.create.draft != "待处理" || w.cur != nil {
		t.Fatal("wrong agent or draft")
	}
}

func TestManagementSaveAndDeleteRollback(t *testing.T) {
	home := isolateHome(t)
	if err := os.WriteFile(filepath.Join(home, ".chatgo"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	w := testWindow()
	w.cfg.Agents = []config.AgentDef{{Name: "old"}}
	w.cfg.MCPServers = []config.MCPServer{{Name: "tools", Command: "demo"}}
	w.loadAgentForm(0)
	w.agentForm.name = "new"
	if w.saveAgent() || w.cfg.Agents[0].Name != "old" {
		t.Fatal("agent save not rolled back")
	}
	w.agentEditorOpen = true
	w.deleteAgent()
	w.confirm.action()
	if len(w.cfg.Agents) != 1 || !w.agentEditorOpen {
		t.Fatal("agent delete lost data")
	}
	w.loadMCPForm(0)
	w.settings.mcp.command = "another"
	if w.saveMCP() || w.cfg.MCPServers[0].Command != "demo" {
		t.Fatal("MCP save not rolled back")
	}
	w.mcp.editorOpen = true
	w.deleteMCP()
	w.confirm.action()
	if len(w.cfg.MCPServers) != 1 || !w.mcp.editorOpen {
		t.Fatal("MCP delete lost data")
	}
}

func TestManagementMCPStatusAndTools(t *testing.T) {
	isolateHome(t)
	w := testWindow()
	w.section = sectionMCP
	w.cfg.MCPServers = []config.MCPServer{{Name: "archive", Enabled: true, Type: "unsupported"}, {Name: "remote", Type: "sse", URL: "https://user:private@example.com/key?token=private", Args: []string{"private"}, OAuth: &config.MCPOAuthConfig{Enabled: true}}}
	if _, err := w.mcpManager.manager.InitializeServer(w.cfg.MCPServers[0]); err == nil {
		t.Fatal("expected error")
	}
	tr := mgo.NewTester(w.view, 720, 520)
	settleUI(tr)
	if strings.Contains(strings.Join(tr.Texts(), " "), "private") {
		t.Fatal("credential visible on card")
	}
	if err := tr.Click("异常"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if !tr.HasText("重试") || tr.HasText("remote") {
		t.Fatal(tr.Texts())
	}
	w.mcp.toolsOpen = true
	w.mcp.toolsServer = "test"
	w.mcp.tools = []mcp.MCPTool{{Name: "read_file", Description: "Project content"}, {Name: "other"}}
	settleUI(tr)
	tr.Type("READ project")
	settleUI(tr)
	if !tr.HasText("read_file") || tr.HasText("other") {
		t.Fatalf("query %q %v", w.mcp.toolQuery, tr.Texts())
	}
	w.loadMCPForm(1)
	w.settings.mcp.name = "archive"
	if w.saveMCP() {
		t.Fatal("duplicate server name accepted")
	}
	w.settings.mcp.name = "remote"
	if !w.saveMCP() || w.cfg.MCPServers[1].OAuth == nil {
		t.Fatal("server edit lost OAuth")
	}
}

func TestManagementKnowledgePages(t *testing.T) {
	w, drain := knowledgeTestWindow(t)
	s := &w.knowledge
	id, err := s.db.CreateKnowledgeBase("文档", "")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < knowledgePageSize+1; i++ {
		if _, err := s.db.ImportText(id, fmt.Sprintf("文档 %d", i), "equal content"); err != nil {
			t.Fatal(err)
		}
	}
	w.reloadKnowledgeBases()
	drain()
	w.setKnowledgeBase(id)
	w.openKnowledgeSearch("")
	s.query = "equal"
	b, _ := w.currentKnowledgeBase()
	w.runKnowledgeSearch(b)
	drain()
	if !s.searchMore || len(s.results) != knowledgePageSize {
		t.Fatalf("first page: %v %v", s.results, s.searchErr)
	}
	first := s.results
	tr := mgo.NewTester(w.view, 900, 650)
	settleUI(tr)
	if err := tr.Click("下一页"); err != nil {
		t.Fatalf("%v %v", err, tr.Texts())
	}
	settleUI(tr)
	drain()
	settleUI(tr)
	if s.searchPage != 1 || s.searchMore || len(s.results) != 1 {
		t.Fatalf("last page: %v %v", s.results, tr.Texts())
	}
	for _, r := range first {
		if r.ChunkID == s.results[0].ChunkID {
			t.Fatal("repeated equal-score result")
		}
	}
	if err := tr.Click("定位原文"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	drain()
	settleUI(tr)
	if err := tr.Click("返回检索结果"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if !tr.HasText("第 2 页") || !tr.HasText("#11") {
		t.Fatal(tr.Texts())
	}
}

func TestManagementKnowledgePasteFailureKeepsInput(t *testing.T) {
	w, drain := knowledgeTestWindow(t)
	s := &w.knowledge
	id, err := s.db.CreateKnowledgeBase("目标", "")
	if err != nil {
		t.Fatal(err)
	}
	w.setKnowledgeBase(id)
	w.openKnowledgePaste()
	s.pasteTitle, s.pasteText = "文档", "待导入正文"
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	w.importKnowledgeText()
	drain()
	if s.busy || !s.pasteOpen || s.pasteTitle != "文档" || s.pasteText != "待导入正文" {
		t.Fatal("failed import cleared input")
	}
}

func TestManagementKnowledgeLocateAndReturn(t *testing.T) {
	w, drain := knowledgeTestWindow(t)
	s := &w.knowledge
	id, err := s.db.CreateKnowledgeBase("指南", "Release Docs")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.db.CreateKnowledgeBase("另一库", "")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.db.ImportText(id, "入门", "# 起步\n\n安装指南\n\n# 部署\n\n独特部署步骤")
	if err != nil {
		t.Fatal(err)
	}
	w.reloadKnowledgeBases()
	drain()
	tr := mgo.NewTester(w.view, 900, 650)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyF)
	settleUI(tr)
	tr.Type("docs 指南")
	settleUI(tr)
	if tr.HasText("另一库") || !tr.HasText("指南") {
		t.Fatal(tr.Texts())
	}
	if err := tr.Click("检索"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	tr.Type("独特部署步骤")
	settleUI(tr)
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	drain()
	settleUI(tr)
	if len(s.results) != 1 {
		t.Fatalf("query=%q results=%v %v", s.query, s.results, tr.Texts())
	}
	if err := tr.Click("定位原文"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	drain()
	settleUI(tr)
	if s.docSel != doc || len(s.chunks) != 2 || s.showChunk != s.chunks[1].ID || s.showChunk == "" {
		t.Fatalf("target=%q doc=%q chunks=%+v", s.showChunk, s.docSel, s.chunks)
	}
	if err := tr.Click("返回检索结果"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if !s.searchOpen || !tr.HasText("定位原文") {
		t.Fatal(tr.Texts())
	}
	b, _ := w.currentKnowledgeBase()
	w.runKnowledgeSearch(b)
	w.setKnowledgeBase(other)
	w.openKnowledgeSearch("")
	w.ensureKnowledgeDocs()
	drain()
	if len(s.results) != 0 || s.docSel != "" || s.query != "" || s.searched {
		t.Fatal("stale search crossed bases")
	}
	file := filepath.Join(t.TempDir(), "new.txt")
	if err := os.WriteFile(file, []byte("new file"), 0600); err != nil {
		t.Fatal(err)
	}
	w.importKnowledgeFiles(id, []string{file})
	drain()
	docs, err := s.db.ListDocuments(id)
	if err != nil || len(docs) != 2 || len(s.docs) != 0 || s.sel != other {
		t.Fatalf("import crossed bases: %+v %v", docs, err)
	}
}
