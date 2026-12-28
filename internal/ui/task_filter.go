package ui

import (
	"fmt"
	"strings"

	"chatgo/internal/ui/kit"
	mcore "chatgo/internal/ui/uikit"
	mgo "github.com/egoist/mygo/ui"
)

type taskFilter struct {
	query  string
	status int
}

func (f *taskFilter) bar(c *mgo.Context, hint string, statuses ...string) []string {
	return f.searchBar(c, true, hint, statuses...)
}

// Settings keeps Cmd+F for navigation across all settings pages.
func (f *taskFilter) settingsBar(c *mgo.Context, hint string, statuses ...string) []string {
	return f.searchBar(c, false, hint, statuses...)
}

func (f *taskFilter) searchBar(c *mgo.Context, shortcut bool, hint string, statuses ...string) []string {
	segments := make([]kit.Segment, len(statuses))
	for i, label := range statuses {
		segments[i].Label = label
	}
	mgo.Row(c).FillWidth().Gap(mcore.Unit(c) * 2).AlignItems(mgo.Center).Wrap().Children(func() {
		in := kit.SearchInput(c, &f.query, kit.SearchInputOptions{Label: hint, Placeholder: hint})
		in.Element.Grow(1).MinWidth(170)
		if shortcut && c.Shortcut(mgo.Cmd, mgo.KeyF) {
			in.Input.Focus()
		}
		kit.SegmentedControl(c, &f.status, segments, kit.SegmentedControlOptions{Label: "筛选状态"})
		if (f.status != 0 || f.query != "") && kit.Button(c, "重置", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
			*f = taskFilter{}
		}
	})
	return strings.Fields(strings.ToLower(f.query))
}

func matchesAllWords(words []string, fields ...string) bool {
	if len(words) == 0 {
		return true
	}
	text := strings.ToLower(strings.Join(fields, "\n"))
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func taskCount(n, total int) string {
	if n == total {
		return fmt.Sprintf("共 %d 项", total)
	}
	return fmt.Sprintf("匹配 %d / %d 项", n, total)
}

func (cw *ChatWindow) filteredTasks(words []string) []int {
	var result []int
	for i, t := range cw.cfg.AutoTasks {
		running := cw.autoRunning[t.ID]
		switch cw.autoFilter.status {
		case 1:
			if !running {
				continue
			}
		case 2:
			if running || !strings.HasPrefix(t.LastNote, "失败") {
				continue
			}
		case 3:
			if !t.Enabled {
				continue
			}
		case 4:
			if t.Enabled {
				continue
			}
		}
		if len(words) == 0 || matchesAllWords(words, t.Name, t.Prompt, t.Workspace, agentLabel(t.Agent), t.LastNote, t.Trigger.Type, scheduleText(t.Schedule)) {
			result = append(result, i)
		}
	}
	return result
}
