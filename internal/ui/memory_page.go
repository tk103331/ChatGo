package ui

import (
	"context"
	"fmt"
	"strings"

	mgo "github.com/egoist/mygo/ui"

	memstore "chatgo/internal/memory"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

type memoryPageState struct {
	loaded bool
	query  string
	items  []memstore.Memory
	status string
}

func (cw *ChatWindow) reloadMemories() {
	if cw.memStore == nil {
		cw.memPage.loaded = true
		cw.memPage.status = "记忆库不可用"
		return
	}
	items, err := cw.memStore.All(500)
	cw.memPage.loaded = true
	if err != nil {
		cw.memPage.status = "读取记忆失败：" + err.Error()
		return
	}
	cw.memPage.items = items
}

// memoryTab is the Settings → 记忆 management page: search, add, adjust
// importance/durability/tags, delete, and consolidate.
func (cw *ChatWindow) memoryTab(c *mgo.Context) {
	if !cw.memPage.loaded {
		cw.reloadMemories()
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	q := strings.ToLower(strings.TrimSpace(cw.memPage.query))
	var items []memstore.Memory
	for _, m := range cw.memPage.items {
		if q == "" || strings.Contains(strings.ToLower(m.Content+" "+m.Kind+" "+strings.Join(m.Tags, " ")), q) {
			items = append(items, m)
		}
	}
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).Gap(u * 2).MaxWidth(860).Children(func() {
			cw.memorySettingsSection(c)
			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
				mgo.Text(c, "记忆").FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
				mgo.Text(c, fmt.Sprintf("共 %d 条", len(cw.memPage.items))).FontSize(caption).TextColor(k.TextMuted)
				mgo.Spacer(c)
				if kit.Button(c, "新增记忆", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus")}).Clicked() {
					cw.askInput("新增记忆", "记忆内容", "", func(content string) {
						if strings.TrimSpace(content) == "" || cw.memStore == nil {
							return
						}
						_, _ = cw.memStore.RememberFull("", "", content, "fact", "", 0.6, "permanent", nil)
						cw.reloadMemories()
						cw.invalidate()
					})
				}
				if kit.Button(c, "整理", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
					if cw.memStore != nil {
						cw.memPage.status = "正在整理记忆…"
						go func() {
							expired, merged, err := cw.consolidateMemories(context.Background())
							cw.postMain(func() {
								if err != nil {
									cw.memPage.status = "整理失败：" + err.Error()
								} else {
									cw.memPage.status = fmt.Sprintf("已清理 %d 条过期记忆，合并 %d 条近重复记忆", expired, merged)
								}
								cw.reloadMemories()
								cw.invalidate()
							})
						}()
					}
				}
			})
			kit.TextInput(c, &cw.memPage.query, kit.TextInputOptions{Label: "搜索记忆", Placeholder: "搜索记忆内容 / 类型 / 标签"})
			if cw.memPage.status != "" {
				mgo.Text(c, cw.memPage.status).FontSize(caption).TextColor(k.TextMuted)
			}
			if len(items) == 0 {
				mgo.Text(c, "没有记忆。可以在对话中说「记住：……」或让 Agent 调用 memory 工具。").FontSize(caption).TextColor(k.TextMuted)
				return
			}
			for _, m := range items {
				m := m
				cardShell(c, "mem:"+m.ID, func() {
					mgo.Text(c, m.Content).FontSize(mcore.FontSize(c, mtheme.BodySize)).MaxLines(4)
					meta := fmt.Sprintf("%s · 重要度 %.1f · %s", m.Kind, m.Importance, m.Durability)
					if m.Workspace != "" {
						meta += " · " + workspaceTitle(m.Workspace)
					}
					if len(m.Tags) > 0 {
						meta += " · #" + strings.Join(m.Tags, " #")
					}
					mgo.Text(c, meta).FontSize(caption).TextColor(k.TextMuted).SingleLine().Ellipsis("…")
					mgo.Row(c).FillWidth().Gap(u / 2).Wrap().Children(func() {
						if kit.Button(c, "更重要", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
							imp := m.Importance + 0.1
							if imp > 1 {
								imp = 1
							}
							if cw.memStore != nil {
								_ = cw.memStore.SetMeta(m.ID, imp, m.Durability, m.Tags)
							}
							cw.reloadMemories()
							cw.invalidate()
						}
						label := "设为临时"
						nextDur := "temporary"
						if m.Durability == "temporary" {
							label = "设为永久"
							nextDur = "permanent"
						}
						if kit.Button(c, label, kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
							if cw.memStore != nil {
								_ = cw.memStore.SetMeta(m.ID, m.Importance, nextDur, m.Tags)
							}
							cw.reloadMemories()
							cw.invalidate()
						}
						if kit.Button(c, "编辑标签", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
							cw.askInput("编辑标签", "逗号分隔", strings.Join(m.Tags, ","), func(s string) {
								var tags []string
								for _, t := range strings.Split(s, ",") {
									if t = strings.TrimSpace(t); t != "" {
										tags = append(tags, t)
									}
								}
								if cw.memStore != nil {
									_ = cw.memStore.SetMeta(m.ID, m.Importance, m.Durability, tags)
								}
								cw.reloadMemories()
								cw.invalidate()
							})
						}
						if kit.Button(c, "删除", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
							if cw.memStore != nil {
								_ = cw.memStore.Delete(m.ID)
							}
							cw.reloadMemories()
							cw.invalidate()
						}
					})
				})
			}
		})
	})
}
