package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/cloudwego/eino/schema"

	"chatgo/internal/llm"
	"chatgo/pkg/models"
)

// skillCatalog returns the visible Skills' metadata lines, e.g.
// "- code-review: 审查代码..." for the system prompt.
func (cw *ChatWindow) skillCatalog() string {
	ids := cw.visibleSkillIDs()
	active := make([]string, 0, len(ids))
	for _, id := range ids {
		if cw.skillRuntime(id) {
			active = append(active, id)
		}
	}
	if len(active) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 可用 Skills\n")
	b.WriteString("下面是可用的 Skill（名称：说明）。与当前任务相关的 Skill 正文已自动附在本提示后；如需其他 Skill，请调用 `skill` 工具按名称加载其完整说明，然后严格遵循。\n")
	for _, id := range active {
		if s := cw.skillByID(id); s != nil {
			b.WriteString("- ")
			b.WriteString(s.Name)
			if desc := strings.TrimSpace(s.Description); desc != "" {
				b.WriteString("：")
				b.WriteString(desc)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// skillPromptFor builds the Skill section for one conversation's request.
func (cw *ChatWindow) skillPromptFor(conv *models.Conversation, query string) string {
	if conv == nil {
		return ""
	}
	ids := cw.visibleSkillIDs()
	active := make([]string, 0, len(ids))
	for _, id := range ids {
		if cw.skillRuntime(id) {
			active = append(active, id)
		}
	}
	if len(active) == 0 {
		return ""
	}
	auto := true
	if cw.cfg != nil {
		auto = cw.cfg.AutoSelectSkills()
	}
	if !auto {
		var parts []string
		for _, id := range active {
			if s := cw.skillByID(id); s != nil && s.Body != "" {
				parts = append(parts, "## Skill: "+s.Name+"\n\n"+s.Body)
			}
		}
		return strings.Join(parts, "\n\n")
	}
	selected := map[string]bool{}
	for _, id := range active {
		if cw.skillPinned[id] {
			selected[id] = true
		}
	}
	for _, id := range cw.autoSelectSkills(active, query) {
		selected[id] = true
	}
	catalog := cw.skillCatalog()
	// If nothing matched, small catalogues can safely load every body so a
	// plain (tool-less) chat still benefits from its Skills.
	if len(selected) == 0 && len(active) <= 3 {
		for _, id := range active {
			selected[id] = true
		}
	}
	var parts []string
	if catalog != "" {
		parts = append(parts, catalog)
	}
	// Stable ordering: keep the Skill list order, not map iteration order.
	for _, id := range active {
		if !selected[id] {
			continue
		}
		if s := cw.skillByID(id); s != nil && s.Body != "" {
			parts = append(parts, "## Skill: "+s.Name+"\n\n"+s.Body)
		}
	}
	return strings.Join(parts, "\n\n")
}

// autoSelectSkills ranks the active Skills against the user's request and
// returns at most three relevant Skill IDs.
func (cw *ChatWindow) autoSelectSkills(ids []string, query string) []string {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return nil
	}
	tokens := skillTokens(query)
	type scored struct {
		id    string
		score int
		order int
	}
	var ranked []scored
	for order, id := range ids {
		s := cw.skillByID(id)
		if s == nil {
			continue
		}
		score := 0
		name := strings.ToLower(s.Name)
		if name != "" && strings.Contains(query, name) {
			score += 20
		}
		hay := strings.ToLower(s.Name + " " + s.Description)
		for _, tk := range tokens {
			if tk == "" {
				continue
			}
			if strings.Contains(hay, tk) {
				if len([]rune(tk)) >= 2 {
					score += 2
				} else {
					score++
				}
			}
		}
		if score > 0 {
			ranked = append(ranked, scored{id: id, score: score, order: order})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].order < ranked[j].order
	})
	const maxAutoSkills = 3
	if len(ranked) > maxAutoSkills {
		ranked = ranked[:maxAutoSkills]
	}
	out := make([]string, 0, len(ranked))
	for _, r := range ranked {
		out = append(out, r.id)
	}
	return out
}

// skillTokens splits a request into lowercase ASCII words and CJK bigrams so
// keyword matching works for both English and Chinese descriptions without a
// tokenizer dependency.
func skillTokens(s string) []string {
	var out []string
	var word []rune
	flush := func() {
		if len(word) == 0 {
			return
		}
		tok := strings.ToLower(string(word))
		if len([]rune(tok)) >= 2 {
			out = append(out, tok)
		}
		word = word[:0]
	}
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			flush()
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			word = append(word, r)
			continue
		}
		flush()
	}
	flush()
	// Add adjacent CJK bigrams; a single-character Han run becomes one token.
	var han []rune
	flushHan := func() {
		if len(han) == 1 {
			out = append(out, string(han))
		}
		for i := 0; i+1 < len(han); i++ {
			out = append(out, string(han[i:i+2]))
		}
		han = han[:0]
	}
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			han = append(han, r)
		} else {
			flushHan()
		}
	}
	flushHan()
	return out
}

// skillToolDefinition builds the implicit `skill` tool React agents can call to
// load a Skill's full instructions on demand.
func (cw *ChatWindow) skillToolDefinition() (llm.ToolDefinition, bool) {
	all := cw.visibleSkillIDs()
	ids := make([]string, 0, len(all))
	for _, id := range all {
		if cw.skillRuntime(id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return llm.ToolDefinition{}, false
	}
	var list []string
	for _, id := range ids {
		if s := cw.skillByID(id); s != nil {
			name := s.Name
			if s.Description != "" {
				name += " — " + s.Description
			}
			list = append(list, name)
		}
	}
	desc := "加载指定 Skill 的完整说明并按其执行。可用 Skill：\n- " + strings.Join(list, "\n- ")
	return llm.ToolDefinition{
		Name:        "skill",
		Description: desc,
		Parameters: map[string]*schema.ParameterInfo{
			"name": {Type: schema.String, Desc: "要加载的 Skill 名称", Required: true},
		},
		Handler: func(ctx context.Context, arguments string) (string, error) {
			var in struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal([]byte(arguments), &in)
			want := strings.TrimSpace(in.Name)
			if want == "" {
				return "", fmt.Errorf("缺少必填参数 name")
			}
			wantLow := strings.ToLower(want)
			for _, id := range cw.visibleSkillIDs() {
				if !cw.skillRuntime(id) {
					continue
				}
				s := cw.skillByID(id)
				if s == nil {
					continue
				}
				if strings.ToLower(s.Name) == wantLow || strings.ToLower(s.ID) == wantLow ||
					strings.ToLower(skillToken(s.Name)) == wantLow {
					if strings.TrimSpace(s.Body) == "" {
						return "该 Skill 没有正文说明。", nil
					}
					return s.Body, nil
				}
			}
			return "", fmt.Errorf("未找到 Skill %q。可用 Skill：%s", want, strings.Join(list, "；"))
		},
	}, true
}
