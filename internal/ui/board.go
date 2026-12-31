package ui

import (
	"fmt"
	"strings"

	cfdbk "github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/fx"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/board"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/pkg/models"
)

type boardState struct {
	store    *board.Store
	loaded   bool
	parallel int
	cards    []board.Card
	title    string
	body     string
	loadErr  string
	filter       taskFilter
	editOpen     bool
	edit         board.Card
	celebrateRun uint64
}

func (cw *ChatWindow) boardStore() *board.Store {
	if cw.board.store == nil {
		cw.board.store = board.DefaultStore()
	}
	return cw.board.store
}

func (cw *ChatWindow) refreshBoard() {
	b, err := cw.boardStore().Load()
	cw.board.loaded = true
	if err != nil {
		cw.board.loadErr = err.Error()
		return
	}
	cw.board.loadErr = ""
	cw.board.parallel = b.Parallel
	cw.board.cards = b.Cards
}

// syncBoardCardOnReply advances the board card linked to a finished reply
// from doing to review, keeping a clipped last reply for the card.
func (cw *ChatWindow) syncBoardCardOnReply(conv *models.Conversation, m *models.Message, err error, stopped bool) {
	if conv == nil || conv.CardID == "" {
		return
	}
	reply := strings.TrimSpace(m.Content)
	if r := []rune(reply); len(r) > 240 {
		reply = string(r[:240]) + "…"
	}
	_, _ = cw.boardStore().Update(conv.CardID, func(c *board.Card) {
		if c.ConvID != "" && c.ConvID != conv.ID {
			return
		}
		c.ConvID = conv.ID
		if c.Column == board.ColumnDoing {
			c.Column = board.ColumnReview
		}
		c.LastReply = reply
		if err != nil && !stopped {
			c.Error = err.Error()
		} else {
			c.Error = ""
		}
	})
	if cw.board.loaded {
		cw.refreshBoard()
	}
	cw.boardAutoRun()
}

func (cw *ChatWindow) startBoardCard(card board.Card) {
	if cw.convManager == nil {
		return
	}
	if !cw.newConversationIn(card.Workspace, card.Agent) || cw.cur == nil {
		return
	}
	cw.cur.CardID = card.ID
	cw.cur.Title = card.Title
	_ = cw.convManager.SaveConversation(cw.cur)
	if _, err := cw.boardStore().Update(card.ID, func(c *board.Card) {
		c.Column = board.ColumnDoing
		c.ConvID = cw.cur.ID
		c.Error = ""
	}); err != nil {
		cw.toast("更新看板失败："+err.Error(), mcore.SeverityWarning)
		return
	}
	cw.draft = card.Body
	if strings.TrimSpace(cw.draft) == "" {
		cw.draft = card.Title
	}
	cw.goSection(sectionChat)
	if cw.board.loaded {
		cw.refreshBoard()
	}
	cw.sendDraftWithSource(&models.MessageSource{
		Kind:   models.SourceBoard,
		Label:  "看板",
		Detail: strings.TrimSpace(card.Title),
	})
}

func (cw *ChatWindow) openBoardCard(card board.Card) {
	if card.ConvID == "" {
		cw.toast("该卡片还没有关联会话", mcore.SeverityInfo)
		return
	}
	cw.openSearchResult(card.ConvID, "")
	cw.invalidate()
}

func (cw *ChatWindow) boardPage(c *mgo.Context) {
	if !cw.board.loaded {
		cw.refreshBoard()
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Box(c).Fill().Children(func() {
		pageShellWide(c, "看板", "开始卡片会新建会话，回复结束后自动进入待验收", func() {
		label := "自动并行：关闭"
		if cw.board.parallel > 0 {
			label = fmt.Sprintf("自动并行：%d", cw.board.parallel)
		}
		mgo.Row(c).Gap(u).AlignItems(mgo.Center).Padding(u, u*2).
			Radius(mtheme.ControlRadius).Background(k.Surface).Border(mtheme.BorderWidth, k.Border).
			Tooltip("开启后自动启动所有待办，筛选不影响执行").Children(func() {
			mgo.Text(c, label).FontSize(caption).TextColor(k.TextMuted).SingleLine()
			if kit.Button(c, "减少", kit.ButtonOptions{Variant: kit.Ghost, Disabled: cw.board.parallel == 0}).Clicked() {
				cw.setBoardParallel(cw.board.parallel - 1)
			}
			if kit.Button(c, "增加", kit.ButtonOptions{Variant: kit.Ghost, Disabled: cw.board.parallel >= 20}).Clicked() {
				cw.setBoardParallel(cw.board.parallel + 1)
			}
			if cw.board.parallel > 0 && kit.Button(c, "暂停自动启动", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("square")}).Clicked() {
				cw.setBoardParallel(0)
			}
		})
		if kit.Button(c, "刷新", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw")}).Clicked() {
			cw.refreshBoard()
		}
	}, func() {
		if cw.board.loadErr != "" {
			inlineBanner(c, mcore.SeverityError, "读取看板失败："+cw.board.loadErr)
		}
		mgo.Row(c).FillWidth().Gap(u*1.5).AlignItems(mgo.Center).Padding(u*2).
			Background(k.Surface).Border(mtheme.BorderWidth, k.Border).Radius(mtheme.CardRadius).Children(func() {
			title := kit.TextInput(c, &cw.board.title, kit.TextInputOptions{Label: "卡片标题", Placeholder: "任务标题"})
			title.Element.MinWidth(140).Grow(0.45)
			if title.Submitted() && strings.TrimSpace(cw.board.title) != "" {
				cw.addBoardCard()
			}
			mgo.Column(c).Grow(1).MinWidth(0).Children(func() {
				body := kit.TextInput(c, &cw.board.body, kit.TextInputOptions{Label: "任务说明", Placeholder: "交给 Agent 的完整说明（可选）"})
				if body.Submitted() && strings.TrimSpace(cw.board.title) != "" {
					cw.addBoardCard()
				}
			})
			if kit.Button(c, "添加卡片", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus"), Disabled: strings.TrimSpace(cw.board.title) == ""}).Clicked() {
				cw.addBoardCard()
			}
		})
		words := cw.board.filter.bar(c, "搜索卡片、项目、Agent 或回复", "全部", "待办", "进行中", "待验收", "完成", "有错误")
		groups, n := cw.board.filteredCards(words)
		cols := board.Columns
		if s := cw.board.filter.status; s > 0 && s <= len(cols) {
			cols = cols[s-1 : s]
		}
		if n != len(cw.board.cards) {
			mgo.Text(c, taskCount(n, len(cw.board.cards))).FontSize(caption).TextColor(k.TextMuted)
		}
		mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			if n == 0 && len(cw.board.cards) > 0 {
				emptyFilterHint(c, "没有匹配的卡片，试试其他关键词或重置筛选")
				return
			}
			perRow := 4
			if w, _ := c.Size(); w < 980 {
				perRow = 2
			}
			for start := 0; start < len(cols); start += perRow {
				mgo.Row(c).FillWidth().Gap(u*3).Padding(0, 0, u*4, 0).AlignItems(mgo.Stretch).Children(func() {
					for _, col := range cols[start:min(start+perRow, len(cols))] {
						cw.boardColumn(c, col, groups[col])
					}
				})
			}
		})
	})
		fx.Confetti(c, cw.board.celebrateRun, func() {}).Absolute().Top(0).Left(0).Right(0).Bottom(0).MinHeight(0).Radius(0).PassThrough()
	})
	cw.boardEditDialog(c)
}

func (s *boardState) filteredCards(words []string) (map[string][]board.Card, int) {
	groups := make(map[string][]board.Card)
	n := 0
	for _, card := range s.cards {
		status := s.filter.status
		if status > 0 && status <= len(board.Columns) && card.Column != board.Columns[status-1] {
			continue
		}
		if status > len(board.Columns) && card.Error == "" {
			continue
		}
		if !matchesAllWords(words, card.Title, card.Body, card.Workspace, agentLabel(card.Agent), card.LastReply, card.Error) {
			continue
		}
		groups[card.Column] = append(groups[card.Column], card)
		n++
	}
	return groups, n
}

func (cw *ChatWindow) setBoardParallel(n int) {
	if err := cw.boardStore().SetParallel(n); err != nil {
		cw.toastErrorDetail("更新并行数失败", err.Error())
		return
	}
	cw.refreshBoard()
	cw.boardAutoRun()
	cw.invalidate()
}

func (cw *ChatWindow) boardEditDialog(c *mgo.Context) {
	b := &cw.board
	kit.Dialog(c, &b.editOpen, kit.DialogOptions{Title: "编辑卡片", Icon: "kanban", Width: 540, KeepOnBackdrop: true, Actions: func() {
		if kit.Button(c, "取消", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
			b.editOpen = false
		}
		if kit.Button(c, "保存卡片", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save"), Disabled: strings.TrimSpace(b.edit.Title) == ""}).Clicked() {
			_, err := cw.boardStore().Update(b.edit.ID, func(card *board.Card) {
				card.Title, card.Body = strings.TrimSpace(b.edit.Title), strings.TrimSpace(b.edit.Body)
			})
			if err != nil {
				cw.toastErrorDetail("保存卡片失败", err.Error())
				return
			}
			b.editOpen = false
			cw.refreshBoard()
			cw.invalidate()
		}
	}}, func() {
		in := kit.TextInput(c, &b.edit.Title, kit.TextInputOptions{Label: "编辑标题", Placeholder: "任务标题"})
		in.Element.FillWidth()
		mcore.AutoFocus(c, in.Input)
		kit.TextArea(c, &b.edit.Body, kit.TextAreaOptions{Label: "编辑说明", Placeholder: "任务说明", MinHeight: 128}).Element.FillWidth()
		if b.edit.ConvID != "" {
			mgo.Text(c, "修改仅更新卡片，不会重新执行任务或更改已发送的内容").TextColor(mcore.Tokens(c).TextMuted)
		}
	})
}

func (cw *ChatWindow) moveBoardCard(card board.Card, to string) {
	if _, err := cw.boardStore().Move(card.ID, to); err != nil {
		cw.toastErrorDetail("移动卡片失败", err.Error())
		return
	}
	sound.Play(sound.Select)
	cw.refreshBoard()
	if to == board.ColumnDone {
		cw.board.celebrateRun++
		cw.boardAutoRun()
	}
	cw.invalidate()
}

func (cw *ChatWindow) addBoardCard() {
	title := strings.TrimSpace(cw.board.title)
	if title == "" {
		return
	}
	body := strings.TrimSpace(cw.board.body)
	ws := cw.workspace
	if cw.cur != nil && cw.cur.Workspace != "" {
		ws = cw.cur.Workspace
	}
	if _, err := cw.boardStore().AddCard(title, body, ws, cw.currentAgentRef()); err != nil {
		cw.toast("添加卡片失败："+err.Error(), mcore.SeverityWarning)
		return
	}
	cw.board.title = ""
	cw.board.body = ""
	cw.board.filter = taskFilter{}
	cw.refreshBoard()
	cw.boardAutoRun()
	cw.invalidate()
}

// currentAgentRef returns the reference the current chat runs with, or "" for
// the built-in Chat agent.
func (cw *ChatWindow) currentAgentRef() string {
	if cw.currentAgent != "" {
		return "agent:" + cw.currentAgent
	}
	return ""
}

func (cw *ChatWindow) boardColumn(c *mgo.Context, col string, cards []board.Card) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	label := map[string]string{
		board.ColumnTodo:   "待办",
		board.ColumnDoing:  "进行中",
		board.ColumnReview: "待验收",
		board.ColumnDone:   "完成",
	}[col]
	dotColor := k.TextMuted
	colIcon := "clock"
	switch col {
	case board.ColumnDoing:
		dotColor = k.Accent
		colIcon = "play"
	case board.ColumnReview:
		dotColor = k.Warning
		colIcon = "eye"
	case board.ColumnDone:
		dotColor = k.Success
		colIcon = "circle-check"
	}
	mgo.Column(c).Key("boardcol:"+col).Grow(1).Basis(0).MinWidth(0).MinHeight(380).
		Gap(u*2.5).Padding(u*3).Background(k.Surface).
		Border(mtheme.BorderWidth, k.Border).Radius(mtheme.CardRadius).Children(func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u * 1.5).Children(func() {
			icons.DrawKubai(c, colIcon, 16, dotColor, col != board.ColumnTodo, false).Shrink(0)
			mgo.Text(c, label).FontWeight(600).FontSize(mcore.FontSize(c, mtheme.BodySize)).Grow(1)
			if col == board.ColumnDoing && len(cards) > 0 {
				cfdbk.LiveDot(c, cfdbk.LiveDotOptions{Text: fmt.Sprintf("%d", len(cards))}).AlignSelf(mgo.Center).Shrink(0)
			} else {
				uiTag(c, fmt.Sprintf("%d", len(cards)))
			}
		})
		if len(cards) == 0 {
			mgo.Column(c).Grow(1).FillWidth().AlignItems(mgo.Center).Justify(mgo.Center).
				Padding(u*6, 0).Children(func() {
				mgo.Text(c, "暂无卡片").FontSize(caption).TextColor(k.TextMuted)
			})
			return
		}
		for _, card := range cards {
			card := card
			item := mgo.Column(c).Key("boardcard:"+card.ID).FillWidth().MinWidth(0).Gap(u*2).Padding(u*3).
				Background(k.Background).Radius(mtheme.CardRadius)
			applyCardHoverGlow(item, k)
			item.Children(func() {
				mgo.Text(c, card.Title).FontSize(mcore.FontSize(c, mtheme.BodySize)).FontWeight(600).MaxLines(2).Tooltip(card.Title)
				if card.Workspace != "" || card.Agent != "" {
					mgo.Text(c, workspaceTitle(card.Workspace)+" · "+agentLabel(card.Agent)).SingleLine().Ellipsis("…").FontSize(caption).TextColor(k.TextMuted).Tooltip(card.Workspace)
				}
				if strings.TrimSpace(card.Body) != "" {
					mgo.Text(c, card.Body).FontSize(caption).TextColor(k.TextMuted).MaxLines(3)
				}
				if card.LastReply != "" && col == board.ColumnReview {
					mgo.Text(c, card.LastReply).FontSize(caption).TextColor(k.TextMuted).MaxLines(3)
				}
				if card.Error != "" {
					inlineBanner(c, mcore.SeverityError, "错误："+card.Error)
				}
				cardActionRow(c, func() {
					if card.ConvID != "" && kit.Button(c, "查看", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("eye")}).Clicked() {
						cw.openBoardCard(card)
					}
					switch col {
					case board.ColumnTodo:
						if kit.Button(c, "开始", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("play")}).Clicked() {
							cw.startBoardCard(card)
						}
					case board.ColumnReview:
						if kit.Button(c, "完成", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("check")}).Clicked() {
							cw.moveBoardCard(card, board.ColumnDone)
						}
						if card.Error != "" && kit.Button(c, "重试", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw")}).Tooltip("新建会话重新执行").Clicked() {
							cw.startBoardCard(card)
						}
					case board.ColumnDone:
						if kit.Button(c, "重新打开", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("refresh-cw")}).Clicked() {
							cw.moveBoardCard(card, board.ColumnTodo)
						}
					}
					if kit.Button(c, "编辑", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("pencil")}).Clicked() {
						cw.board.edit, cw.board.editOpen = card, true
					}
					if cardDeleteButton(c, false).Clicked() {
						cw.askConfirm("删除卡片", "确定删除「"+card.Title+"」？关联会话会保留，正在执行的任务不会停止。", func() {
							if err := cw.boardStore().Delete(card.ID); err != nil {
								cw.toastErrorDetail("删除卡片失败", err.Error())
								return
							}
							cw.refreshBoard()
							cw.invalidate()
						})
					}
				})
			})
		}
	})
}

// boardAutoRun starts todo cards in background subagent conversations while
// the number of doing cards is below the configured parallel limit.
func (cw *ChatWindow) boardAutoRun() {
	if !cw.board.loaded || cw.board.loadErr != "" || cw.board.parallel <= 0 || cw.convManager == nil {
		return
	}
	doing := 0
	for _, c := range cw.board.cards {
		if c.Column == board.ColumnDoing && c.ConvID != "" {
			doing++
		}
	}
	for _, card := range cw.board.cards {
		if doing >= cw.board.parallel {
			break
		}
		if card.Column != board.ColumnTodo {
			continue
		}
		if cw.startBoardCardBackground(card) {
			doing++
		}
	}
}

// startBoardCardBackground creates a child conversation for card and runs it
// asynchronously. The card moves to review when the child finishes.
func (cw *ChatWindow) startBoardCardBackground(card board.Card) bool {
	task := strings.TrimSpace(card.Body)
	if task == "" {
		task = card.Title
	}
	opts := subagentOpts{
		Task: task, Agent: card.Agent, Workspace: card.Workspace,
		Title: card.Title, CardID: card.ID,
	}
	opts.OnDone = func(childID, reply string, err error) {
		cw.postMain(func() {
			_, _ = cw.boardStore().Update(card.ID, func(c *board.Card) {
				if c.ConvID != "" && c.ConvID != childID {
					return
				}
				if c.ConvID == "" {
					c.ConvID = childID
				}
				if c.Column == board.ColumnDoing {
					c.Column = board.ColumnReview
				}
				r := strings.TrimSpace(reply)
				if rr := []rune(r); len(rr) > 240 {
					r = string(rr[:240]) + "…"
				}
				c.LastReply = r
				if err != nil {
					c.Error = err.Error()
				} else {
					c.Error = ""
				}
			})
			if cw.board.loaded {
				cw.refreshBoard()
			}
			cw.boardAutoRun()
			cw.invalidate()
		})
	}
	childID, _, err := cw.spawnSubagentAsyncWithID(nil, nil, opts)
	if err != nil {
		_, _ = cw.boardStore().Update(card.ID, func(c *board.Card) { c.Error = err.Error() })
		if cw.board.loaded {
			cw.refreshBoard()
		}
		return false
	}
	_, _ = cw.boardStore().Update(card.ID, func(c *board.Card) {
		c.Column = board.ColumnDoing
		c.ConvID = childID
		c.Error = ""
	})
	if cw.board.loaded {
		cw.refreshBoard()
	}
	return true
}
