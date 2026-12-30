package ui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	memstore "chatgo/internal/memory"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
	cdisp "github.com/ELY-Open-Source/CrychicUI/display"
	cfdbk "github.com/ELY-Open-Source/CrychicUI/feedback"
	mgo "github.com/egoist/mygo/ui"
)

const memoryPageSize = 12

type memoryPageState struct {
	loaded, busy    bool
	tab, page       int
	filter          taskFilter
	items           []memstore.Memory
	status, loadErr string
	edit            *memoryEdit
}

type memoryEdit struct {
	original   memstore.Memory
	text, tags string
	temporary  bool
	importance float64
}

func (cw *ChatWindow) reloadMemories() {
	s := &cw.memPage
	s.loaded = true
	s.loadErr = ""
	if cw.memStore == nil {
		s.loadErr = "记忆库不可用"
		return
	}
	items, err := cw.memStore.ForManagement()
	if err != nil {
		s.loadErr = "读取记忆失败：" + err.Error()
		return
	}
	s.items = items
}

func (s *memoryPageState) matches(words []string) []int {
	var rows []int
	for i, m := range s.items {
		if s.filter.status == 1 && m.Durability != "permanent" || s.filter.status == 2 && m.Durability != "temporary" {
			continue
		}
		if len(words) == 0 || matchesAllWords(words, m.Content, m.Kind, m.Workspace, m.Agent, strings.Join(m.Tags, " ")) {
			rows = append(rows, i)
		}
	}
	return rows
}

func (cw *ChatWindow) memoryTab(c *mgo.Context) {
	s := &cw.memPage
	u := mcore.Unit(c)
	k := mcore.Tokens(c)
	settingsColumn(c, func() {
		oldTab := s.tab
		settingsHeader(c, "长期记忆", "配置长期记忆与向量检索，或直接查看、编辑和整理已保存的记忆。", func() {
			kit.SegmentedControl(c, &s.tab, []kit.Segment{{Label: "记忆设置"}, {Label: "管理记忆"}}, kit.SegmentedControlOptions{Label: "长期记忆"})
		})
		if s.tab == 0 {
			mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
				mgo.Column(c).FillWidth().Gap(u*3).Padding(0, 0, u*6, 0).Children(func() {
					cw.memorySettingsSection(c)
				})
			})
			return
		}
		if !s.loaded || oldTab != s.tab {
			cw.reloadMemories()
		}
		before := s.filter
		words := s.filter.settingsBar(c, "搜索内容、标签、类型、工作区或 Agent", "全部", "永久", "临时")
		if before != s.filter {
			s.page = 0
		}
		rows := s.matches(words)
		refresh := false
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Wrap().Gap(u).Children(func() {
			mgo.Text(c, taskCount(len(rows), len(s.items))).TextColor(k.TextMuted).Grow(1)
			if kit.Button(c, "刷新", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("refresh-cw")}).Clicked() {
				refresh = true
			}
			blocked := s.busy || s.edit != nil || s.loadErr != ""
			if kit.Button(c, "新增记忆", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus"), Disabled: blocked}).Clicked() {
				s.edit = &memoryEdit{importance: 0.6}
			}
			if kit.Button(c, "整理", kit.ButtonOptions{Icon: icons.Must("star"), Disabled: blocked}).Clicked() {
				cw.askConfirmAs("整理全部记忆", "将清理所有工作区的过期记忆并合并近重复内容，包含筛选外的记忆。", "整理", cw.organizeMemories)
			}
		})
		if refresh {
			cw.reloadMemories()
			rows = s.matches(words)
			cw.invalidate()
		}
		pages := max(1, (len(rows)+memoryPageSize-1)/memoryPageSize)
		s.page = min(s.page, pages-1)
		if s.busy {
			cfdbk.IndeterminateBar(c, "正在处理记忆").Height(2.5)
		}
		if s.status != "" {
			inlineBanner(c, mcore.SeverityInfo, s.status)
		}
		if s.loadErr != "" {
			inlineBanner(c, mcore.SeverityError, s.loadErr)
			return
		}
		if s.edit != nil {
			cw.memoryEditor(c)
			return
		}
		if len(rows) == 0 {
			label := "没有匹配的记忆，可重置筛选。"
			if len(s.items) == 0 {
				label = "还没有记忆。可以新增，或在对话中说「记住：……」。"
			}
			emptyFilterHint(c, label)
			return
		}
		if pages > 1 {
			mgo.Row(c).AlignItems(mgo.Center).Gap(u).Children(func() {
				if kit.Button(c, "上一页", kit.ButtonOptions{Icon: icons.Must("chevron-left"), Disabled: s.page == 0}).Clicked() {
					s.page--
				}
				mgo.Text(c, fmt.Sprintf("%d / %d", s.page+1, pages))
				if kit.Button(c, "下一页", kit.ButtonOptions{Icon: icons.Must("chevron-right"), Disabled: s.page >= pages-1}).Clicked() {
					s.page++
				}
			})
		}
		start := s.page * memoryPageSize
		mgo.Scroll(c).Key(fmt.Sprintf("mem:%d:%d:%s", s.page, s.filter.status, s.filter.query)).Grow(1).MinHeight(0).Children(func() {
			mgo.Column(c).FillWidth().Gap(2 * u).Children(func() {
				for _, i := range rows[start:min(start+memoryPageSize, len(rows))] {
					cw.memoryCard(c, s.items[i])
				}
			})
		})
	})
}

func (cw *ChatWindow) memoryCard(c *mgo.Context, m memstore.Memory) {
	s := &cw.memPage
	k := mcore.Tokens(c)
	u := mcore.Unit(c)
	cardShell(c, "mem:"+m.ID, func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Wrap().Children(func() {
			permanent := m.Durability != "temporary"
			dur := "永久"
			if !permanent {
				dur = "临时"
			}
			cdisp.StatusBadge(c, dur, permanent)
			if m.Kind != "" {
				uiTag(c, m.Kind)
			}
			uiToneTag(c, fmt.Sprintf("重要度 %.1f", m.Importance), k.Accent)
			mgo.Spacer(c)
			mgo.Text(c, m.UpdatedAt.Format(time.DateOnly)).
				FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted).Shrink(0)
		})
		mgo.Text(c, m.Content).MaxLines(4)
		var parts []string
		if m.Workspace != "" {
			parts = append(parts, workspaceTitle(m.Workspace))
		} else {
			parts = append(parts, "全局")
		}
		if m.Agent != "" {
			parts = append(parts, m.Agent)
		}
		if len(m.Tags) > 0 {
			parts = append(parts, "#"+strings.Join(m.Tags, " #"))
		}
		mgo.Text(c, strings.Join(parts, " · ")).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
		mgo.Row(c).Gap(u).Wrap().Children(func() {
			if kit.Button(c, "编辑", kit.ButtonOptions{Icon: icons.Must("pencil"), Disabled: s.busy}).Clicked() {
				s.edit = &memoryEdit{original: m, text: m.Content, tags: strings.Join(m.Tags, ", "), importance: m.Importance, temporary: m.Durability == "temporary"}
			}
			if kit.Button(c, "复制全文", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("copy")}).Clicked() {
				c.WriteClipboard(m.Content)
				cw.toast("已复制记忆", mcore.SeveritySuccess)
			}
			if kit.Button(c, "删除", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("trash"), Disabled: s.busy}).Clicked() {
				cw.askConfirm("删除记忆", "确定删除「"+truncate(m.Content, 60)+"」？", func() {
					if cw.memStore == nil {
						return
					}
					if err := cw.memStore.Edit(m, nil); err != nil {
						cw.toastErrorDetail("删除记忆失败", err.Error())
					} else {
						cw.toast("已删除记忆", mcore.SeveritySuccess)
					}
					cw.reloadMemories()
					cw.invalidate()
				})
			}
		})
	})
}

func (cw *ChatWindow) memoryEditor(c *mgo.Context) {
	f := cw.memPage.edit
	u := mcore.Unit(c)
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
			scope := firstNonEmptyStr(f.original.Workspace, "全局") + " · " + firstNonEmptyStr(f.original.Agent, "所有 Agent")
			mgo.Text(c, scope).FontWeight(600)
			kit.TextArea(c, &f.text, kit.TextAreaOptions{Label: "记忆内容", Placeholder: "记忆内容", MinHeight: u * 20, MaxHeight: u * 55})
			kit.TextInput(c, &f.tags, kit.TextInputOptions{Label: "标签", Placeholder: "标签，用逗号分隔"})
			kit.SwitchRow(c, &f.temporary, "临时记忆", kit.SwitchRowOptions{})
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Wrap().Children(func() {
				if kit.Button(c, "降低", kit.ButtonOptions{Disabled: f.importance <= 0 || f.original.ID == "" && f.importance <= 0.101}).Clicked() {
					f.importance = max(0, math.Round((f.importance-0.1)*10)/10)
				}
				mgo.Text(c, fmt.Sprintf("重要度 %.1f", f.importance))
				if kit.Button(c, "提高", kit.ButtonOptions{Disabled: f.importance >= 1}).Clicked() {
					f.importance = min(1, math.Round((f.importance+0.1)*10)/10)
				}
			})
			mgo.Row(c).Gap(u).Children(func() {
				if kit.Button(c, "保存记忆", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save"), Disabled: strings.TrimSpace(f.text) == ""}).Clicked() {
					cw.saveMemoryEdit()
				}
				if kit.Button(c, "取消", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
					cw.memPage.edit = nil
				}
			})
		})
	})
}

func (cw *ChatWindow) saveMemoryEdit() {
	s := &cw.memPage
	f := s.edit
	if f == nil || cw.memStore == nil {
		return
	}
	m := f.original
	m.Content = f.text
	m.Importance = f.importance
	m.Tags = strings.Split(strings.ReplaceAll(f.tags, "，", ","), ",")
	m.Durability = "permanent"
	if f.temporary {
		m.Durability = "temporary"
	}
	var err error
	if m.ID == "" {
		_, err = cw.memStore.RememberFull("", "", m.Content, "fact", "", m.Importance, m.Durability, m.Tags)
	} else {
		err = cw.memStore.Edit(f.original, &m)
	}
	if err != nil {
		cw.toastErrorDetail("保存记忆失败", err.Error())
		return
	}
	s.edit = nil
	s.page = 0
	cw.reloadMemories()
	cw.toast("记忆已保存", mcore.SeveritySuccess)
	cw.invalidate()
}

func (cw *ChatWindow) organizeMemories() {
	s := &cw.memPage
	if s.busy || cw.memStore == nil {
		return
	}
	s.busy = true
	s.status = "正在整理记忆…"
	go func() {
		expired, merged, err := cw.consolidateMemories(context.Background())
		cw.postMain(func() {
			s.busy = false
			s.status = fmt.Sprintf("已清理 %d 条过期记忆，合并 %d 条近重复记忆", expired, merged)
			if err != nil {
				s.status = "整理失败：" + err.Error()
			}
			cw.reloadMemories()
			cw.invalidate()
		})
	}()
}
