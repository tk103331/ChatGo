package ui

import (
	"context"
	"fmt"
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// memorySettingsSection is the configuration block at the top of the 记忆
// page: enable switches, retrieval/embedding settings and maintenance actions.
func (cw *ChatWindow) memorySettingsSection(c *mgo.Context) {
	if cw.cfg == nil {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	save := func() { _ = config.SaveConfig(cw.cfg) }
	card := mgo.Column(c).FillWidth().Gap(u * 2).Padding(u * 2).Radius(mtheme.ControlRadius).
		Background(k.Surface)
	card.Children(func() {
		mgo.Text(c, "记忆设置").FontWeight(600)
		on := cw.cfg.MemoryOn()
		if kit.SwitchRow(c, &on, "启用长期记忆", kit.SwitchRowOptions{
			Hint: "关闭后不检索也不抽取新记忆，已有记忆会保留。",
		}).Changed() {
			cw.cfg.MemoryEnabled = &on
			save()
		}
		extract := cw.cfg.LLMExtractOn()
		if kit.SwitchRow(c, &extract, "用工具模型抽取记忆", kit.SwitchRowOptions{
			Hint: "开启后由工具模型判断哪些对话内容值得记住；失败时回退到启发式抽取。",
		}).Changed() {
			cw.cfg.Memory.LLMExtract = &extract
			save()
		}
		rewrite := cw.cfg.QueryRewriteOn()
		if kit.SwitchRow(c, &rewrite, "检索前改写查询", kit.SwitchRowOptions{
			Hint: "让工具模型把问题改写成更适合检索的关键词（最多等待 1.5 秒）。",
		}).Changed() {
			cw.cfg.Memory.QueryRewrite = &rewrite
			save()
		}
		consolidate := cw.cfg.ConsolidateLLMOn()
		if kit.SwitchRow(c, &consolidate, "整理时用模型合并近重复记忆", kit.SwitchRowOptions{
			Hint: "对相似度处于边界的记忆让工具模型生成合并文本。",
		}).Changed() {
			cw.cfg.Memory.ConsolidateLLM = &consolidate
			save()
		}

		providerName := strings.TrimSpace(cw.cfg.Memory.EmbeddingProvider)
		opts := []kit.SelectOption[string]{{Value: "", Label: "关闭（仅关键词检索）"}}
		seen := map[string]bool{"": true}
		for _, p := range cw.cfg.Providers {
			if seen[p.Name] {
				continue
			}
			seen[p.Name] = true
			opts = append(opts, kit.SelectOption[string]{
				Value: p.Name, Label: p.Name + " · OpenAI 兼容 /embeddings",
			})
		}
		if !seen[providerName] {
			opts = append(opts, kit.SelectOption[string]{Value: providerName, Label: providerName + "（当前）"})
		}
		mgo.Text(c, "Embedding Provider（向量检索）").FontSize(small).TextColor(k.TextMuted)
		if r := kit.Select(c, &providerName, opts, kit.SelectOptions{
			Label: "Embedding Provider", Placeholder: "选择向量模型提供方",
		}); r.Changed() {
			cw.cfg.Memory.EmbeddingProvider = providerName
			save()
		}
		kit.TextInput(c, &cw.cfg.Memory.EmbeddingModel, kit.TextInputOptions{
			Label: "Embedding 模型（可选）", Placeholder: "Embedding 模型（可选），例如 text-embedding-3-small",
		})
		minSim := cw.cfg.Memory.MinSimilarity
		if minSim <= 0 {
			minSim = 0.25
		}
		simOpts := []kit.SelectOption[float64]{
			{Value: 0.15, Label: "15%（宽松）"},
			{Value: 0.25, Label: "25%（默认）"},
			{Value: 0.35, Label: "35%"},
			{Value: 0.5, Label: "50%（严格）"},
			{Value: 0.7, Label: "70%（很严格）"},
		}
		hasSim := false
		for _, o := range simOpts {
			if o.Value == minSim {
				hasSim = true
				break
			}
		}
		if !hasSim {
			simOpts = append(simOpts, kit.SelectOption[float64]{Value: minSim, Label: fmt.Sprintf("%.0f%%（当前）", minSim*100)})
		}
		mgo.Text(c, "向量检索相似度阈值").FontSize(small).TextColor(k.TextMuted)
		if r := kit.Select(c, &minSim, simOpts, kit.SelectOptions{
			Label: "相似度阈值", Placeholder: "选择向量检索阈值",
		}); r.Changed() {
			cw.cfg.Memory.MinSimilarity = minSim
			save()
		}
		mgo.Row(c).Gap(u).AlignItems(mgo.Center).Wrap().Children(func() {
			if kit.Button(c, "保存记忆设置", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
				cw.cfg.Memory.EmbeddingProvider = strings.TrimSpace(cw.cfg.Memory.EmbeddingProvider)
				cw.cfg.Memory.EmbeddingModel = strings.TrimSpace(cw.cfg.Memory.EmbeddingModel)
				save()
				cw.toast("记忆设置已保存", mcore.SeveritySuccess)
			}
			if kit.Button(c, "重建向量", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
				if cw.embeddingClient() == nil {
					cw.toast("请先配置 Embedding Provider", mcore.SeverityWarning)
					return
				}
				cw.memPage.status = "正在重建向量…"
				go func() {
					cw.backfillMemoryEmbeddings(context.Background())
					cw.postMain(func() {
						cw.memPage.status = "向量重建完成"
						cw.reloadMemories()
						cw.invalidate()
					})
				}()
			}
			if kit.Button(c, "清除全部记忆", kit.ButtonOptions{Variant: kit.Danger}).Clicked() {
				cw.askConfirm("清除全部记忆", "确定清除所有工作区与 Agent 的记忆？此操作不可撤销。", func() {
					if cw.memStore != nil {
						_ = cw.memStore.ClearAll()
					}
					cw.reloadMemories()
					cw.memPage.status = "已清除全部记忆"
					cw.invalidate()
				})
			}
		})
		if cw.memPage.status != "" {
			mgo.Text(c, cw.memPage.status).FontSize(small).TextColor(k.TextMuted)
		}
	})
}
