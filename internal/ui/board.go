package ui

import (
	"fmt"
	"strings"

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
	cw.sendDraft()
}

func (cw *ChatWindow) openBoardCard(card board.Card) {
	if card.ConvID == "" {
		cw.toast("该卡片还没有关联会话", mcore.SeverityInfo)
		return
	}
	cw.goSection(sectionChat)
	cw.selectConversation(card.ConvID)
	cw.invalidate()
}

func (cw *ChatWindow) boardPage(c *mgo.Context) {
	if !cw.board.loaded {
		cw.refreshBoard()
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Column(c).Fill().Padding(u * 4).Gap(u * 3).Children(func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
			mgo.Column(c).Grow(1).Gap(u / 2).Children(func() {
				mgo.Text(c, "看板").FontSize(mcore.FontSize(c, mtheme.H2Size)).FontWeight(600)
				mgo.Text(c, "待办 → 进行中 → 待验收 → 完成；开始卡片会新建会话，回复结束后自动进入待验收").TextColor(k.TextMuted).FontSize(caption)
			})
		})
		if cw.board.loadErr != "" {
			mgo.Text(c, "读取看板失败："+cw.board.loadErr).TextColor(k.Danger).FontSize(caption)
		}
		mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
			label := "自动并行：关闭"
			if cw.board.parallel > 0 {
				label = fmt.Sprintf("自动并行：%d", cw.board.parallel)
			}
			mgo.Text(c, label).FontSize(caption).TextColor(k.TextMuted)
			if kit.Button(c, "减少", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				next := cw.board.parallel - 1
				if next < 0 {
					next = 0
				}
				_ = cw.boardStore().SetParallel(next)
				cw.refreshBoard()
				cw.boardAutoRun()
				cw.invalidate()
			}
			if kit.Button(c, "增加", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				next := cw.board.parallel + 1
				if cw.board.parallel == 0 {
					next = 1
				}
				if next > 20 {
					next = 20
				}
				_ = cw.boardStore().SetParallel(next)
				cw.refreshBoard()
				cw.boardAutoRun()
				cw.invalidate()
			}
			mgo.Text(c, "开启后会自动启动待办卡片并在完成后拉取下一张（后台子代理执行）").FontSize(caption).TextColor(k.TextMuted)
		})
		mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
			title := kit.TextInput(c, &cw.board.title, kit.TextInputOptions{Label: "卡片标题", Placeholder: "任务标题"})
			if title.Submitted() && strings.TrimSpace(cw.board.title) != "" {
				cw.addBoardCard()
			}
			mgo.Column(c).Grow(1).MinWidth(0).Children(func() {
				body := kit.TextInput(c, &cw.board.body, kit.TextInputOptions{Label: "任务说明", Placeholder: "交给 Agent 的完整说明（可选）"})
				if body.Submitted() && strings.TrimSpace(cw.board.title) != "" {
					cw.addBoardCard()
				}
			})
			if kit.Button(c, "添加卡片", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus")}).Clicked() && strings.TrimSpace(cw.board.title) != "" {
				cw.addBoardCard()
			}
		})
		mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			mgo.Row(c).FillWidth().Gap(u * 2).AlignItems(mgo.Start).Children(func() {
				for _, col := range board.Columns {
					cw.boardColumn(c, col)
				}
			})
		})
	})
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

func (cw *ChatWindow) boardColumn(c *mgo.Context, col string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	label := map[string]string{
		board.ColumnTodo:   "待办",
		board.ColumnDoing:  "进行中",
		board.ColumnReview: "待验收",
		board.ColumnDone:   "完成",
	}[col]
	var cards []board.Card
	for _, card := range cw.board.cards {
		if card.Column == col {
			cards = append(cards, card)
		}
	}
	mgo.Column(c).Key("boardcol:"+col).Grow(1).Basis(0).MinWidth(0).Gap(u*2).Padding(u*2).
		Background(k.Background).Border(mtheme.BorderWidth, k.Border).Radius(mtheme.CardRadius).Children(func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
			mgo.Text(c, label).FontWeight(600).FontSize(caption)
			mgo.Text(c, fmt.Sprintf("%d", len(cards))).FontSize(caption).TextColor(k.TextMuted)
		})
		if len(cards) == 0 {
			mgo.Text(c, "暂无卡片").FontSize(caption).TextColor(k.TextMuted)
			return
		}
		for _, card := range cards {
			card := card
			cardShell(c, "boardcard:"+card.ID, func() {
				mgo.Text(c, card.Title).FontSize(mcore.FontSize(c, mtheme.BodySize)).FontWeight(600).MaxLines(2)
				if strings.TrimSpace(card.Body) != "" {
					mgo.Text(c, card.Body).FontSize(caption).TextColor(k.TextMuted).MaxLines(3)
				}
				if card.LastReply != "" && col == board.ColumnReview {
					mgo.Text(c, card.LastReply).FontSize(caption).TextColor(k.TextMuted).MaxLines(3)
				}
				if card.Error != "" {
					mgo.Text(c, "错误："+card.Error).FontSize(caption).TextColor(k.Danger).MaxLines(2)
				}
				mgo.Row(c).FillWidth().Gap(u / 2).Wrap().Children(func() {
					switch col {
					case board.ColumnTodo:
						if kit.Button(c, "开始", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("play")}).Clicked() {
							cw.startBoardCard(card)
						}
					case board.ColumnDoing:
						if card.ConvID != "" && kit.Button(c, "查看", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
							cw.openBoardCard(card)
						}
					case board.ColumnReview:
						if card.ConvID != "" && kit.Button(c, "查看", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
							cw.openBoardCard(card)
						}
						if kit.Button(c, "完成", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("check")}).Clicked() {
							_, _ = cw.boardStore().Move(card.ID, board.ColumnDone)
							cw.refreshBoard()
							cw.boardAutoRun()
							cw.invalidate()
						}
					case board.ColumnDone:
						if kit.Button(c, "重新打开", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
							_, _ = cw.boardStore().Move(card.ID, board.ColumnTodo)
							cw.refreshBoard()
							cw.invalidate()
						}
					}
					if kit.Button(c, "删除", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
						_ = cw.boardStore().Delete(card.ID)
						cw.refreshBoard()
						cw.invalidate()
					}
				})
			})
		}
	})
}

// boardAutoRun starts todo cards in background subagent conversations while
// the number of doing cards is below the configured parallel limit.
func (cw *ChatWindow) boardAutoRun() {
	if !cw.board.loaded || cw.board.parallel <= 0 || cw.convManager == nil {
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
