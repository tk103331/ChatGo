package icons

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yldm-tech/mygo-kubai-icons/kubai"
)

// KubaiIconPrefix marks an Agent / connection Icon value as a built-in Kubai
// icon reference (e.g. "kubai:rocket") instead of a local image file path.
const KubaiIconPrefix = "kubai:"

// AgentKubaiCategory groups curated Agent Kubai icons for the icon picker.
type AgentKubaiCategory struct {
	ID    string
	Label string
}

// AgentKubaiPreset describes one selectable Kubai icon for Agents.
type AgentKubaiPreset struct {
	ID       string
	Label    string
	Category string
	Keywords string
}

// AgentKubaiCategories lists the picker filter tabs in display order.
var AgentKubaiCategories = []AgentKubaiCategory{
	{ID: "all", Label: "全部"},
	{ID: "ai", Label: "智能助手"},
	{ID: "dev", Label: "开发工程"},
	{ID: "creative", Label: "创意写作"},
	{ID: "research", Label: "研究分析"},
	{ID: "work", Label: "效率协作"},
	{ID: "fun", Label: "趣味形象"},
}

// AgentKubaiPresets is the curated set of 60 layered Kubai icons available for
// Agent, ACP, A2A and AG-UI avatars. Every entry maps to a Kubai constructor in
// Kubai(name) and a valid embedded Lucide fallback in lucideFallbackName(name).
var AgentKubaiPresets = []AgentKubaiPreset{
	// 智能助手
	{ID: "bot", Label: "智能助手", Category: "ai", Keywords: "ai bot assistant 机器人 智能 助手"},
	{ID: "bot-plain", Label: "经典机器人", Category: "ai", Keywords: "robot bot 机器人"},
	{ID: "bot-heart", Label: "贴心伙伴", Category: "ai", Keywords: "companion heart care 陪伴 伙伴"},
	{ID: "brain", Label: "思考大脑", Category: "ai", Keywords: "think reason mind 推理 思考 大脑"},
	{ID: "sparkles", Label: "灵感火花", Category: "ai", Keywords: "sparkle magic ai 灵感 魔法"},
	{ID: "wand", Label: "魔法棒", Category: "ai", Keywords: "magic create 生成 魔法"},
	{ID: "lightbulb", Label: "创意点子", Category: "ai", Keywords: "idea creative 创意 灯泡 想法"},
	{ID: "atom", Label: "科学核心", Category: "ai", Keywords: "science physics tech 科学 原子"},
	{ID: "astronaut", Label: "宇航员", Category: "ai", Keywords: "space explorer 探索 宇航 太空"},
	{ID: "ufo", Label: "外星探索", Category: "ai", Keywords: "alien space 飞碟 科幻"},

	// 开发工程
	{ID: "code", Label: "代码专家", Category: "dev", Keywords: "dev programming 编程 代码 开发"},
	{ID: "terminal", Label: "终端黑客", Category: "dev", Keywords: "cli shell bash 命令行 终端"},
	{ID: "bug", Label: "调试排错", Category: "dev", Keywords: "debug fix qa 测试 除虫 调试"},
	{ID: "cpu", Label: "系统内核", Category: "dev", Keywords: "hardware chip perf 芯片 性能 内核"},
	{ID: "database", Label: "数据架构", Category: "dev", Keywords: "sql db storage 数据库 存储"},
	{ID: "server", Label: "运维服务", Category: "dev", Keywords: "ops backend infra 服务器 后端 运维"},
	{ID: "git-branch", Label: "版本分支", Category: "dev", Keywords: "git review pr 分支 审查"},
	{ID: "workflow", Label: "自动化流", Category: "dev", Keywords: "pipeline automation 工作流 自动化"},
	{ID: "wrench", Label: "工程工具", Category: "dev", Keywords: "tool fix 维修 工具"},
	{ID: "blocks", Label: "模块构建", Category: "dev", Keywords: "plugin mcp 组件 插件 模块"},
	{ID: "shield-check", Label: "安全审计", Category: "dev", Keywords: "security audit 安全 审计 防护"},
	{ID: "rocket", Label: "极速发布", Category: "dev", Keywords: "launch ship deploy 发布 火箭"},

	// 创意写作
	{ID: "pencil", Label: "写作编辑", Category: "creative", Keywords: "write copy edit 写作 文案 编辑"},
	{ID: "feather", Label: "文学润色", Category: "creative", Keywords: "essay story prose 羽毛 润色 文学"},
	{ID: "palette", Label: "视觉设计", Category: "creative", Keywords: "design ui art 设计 调色盘 美术"},
	{ID: "camera", Label: "影像视觉", Category: "creative", Keywords: "photo vision image 摄影 图像 相机"},
	{ID: "music", Label: "音频音乐", Category: "creative", Keywords: "audio song sound 音乐 音频"},
	{ID: "headphones", Label: "播客语音", Category: "creative", Keywords: "podcast listen 耳机 语音 播客"},
	{ID: "mic", Label: "语音主持", Category: "creative", Keywords: "voice speech 麦克风 配音 语音"},
	{ID: "video", Label: "视频制作", Category: "creative", Keywords: "film clip media 视频 剪辑"},

	// 研究分析
	{ID: "search", Label: "深度检索", Category: "research", Keywords: "research find 搜索 检索 调研"},
	{ID: "book-open", Label: "知识百科", Category: "research", Keywords: "docs wiki read 文档 知识 阅读"},
	{ID: "graduation-cap", Label: "导师教学", Category: "research", Keywords: "tutor learn teach 导师 学习 教育"},
	{ID: "microscope", Label: "微观研判", Category: "research", Keywords: "lab bio detail 显微镜 研究"},
	{ID: "telescope", Label: "前沿洞察", Category: "research", Keywords: "future trend 望远镜 洞察 趋势"},
	{ID: "flask", Label: "实验探索", Category: "research", Keywords: "experiment test 实验 化学"},
	{ID: "chart-column", Label: "数据分析", Category: "research", Keywords: "analytics bi 统计 图表 数据"},
	{ID: "trending-up", Label: "增长策略", Category: "research", Keywords: "growth finance 增长 金融 策略"},
	{ID: "scale", Label: "法务合规", Category: "research", Keywords: "law legal balance 法律 合规 天平"},
	{ID: "globe", Label: "翻译出海", Category: "research", Keywords: "translate world i18n 翻译 全球"},

	// 效率协作
	{ID: "briefcase", Label: "商务顾问", Category: "work", Keywords: "business work pm 产品 商务 顾问"},
	{ID: "kanban", Label: "项目管理", Category: "work", Keywords: "board task 看板 项目 管理"},
	{ID: "compass", Label: "导航规划", Category: "work", Keywords: "guide plan 指南针 规划 导航"},
	{ID: "target", Label: "目标聚焦", Category: "work", Keywords: "goal okr focus 目标 聚焦"},
	{ID: "clock", Label: "日程定时", Category: "work", Keywords: "schedule time 时间 日程 定时"},
	{ID: "mail", Label: "邮件沟通", Category: "work", Keywords: "email message 邮件 客服 沟通"},
	{ID: "megaphone", Label: "运营推广", Category: "work", Keywords: "marketing growth 运营 营销 推广"},
	{ID: "banknote", Label: "财务估算", Category: "work", Keywords: "money cost budget 财务 预算"},

	// 趣味形象
	{ID: "cat", Label: "灵巧猫咪", Category: "fun", Keywords: "pet cute animal 猫 猫咪"},
	{ID: "dog", Label: "忠诚小狗", Category: "fun", Keywords: "pet loyal animal 狗 小狗"},
	{ID: "bird", Label: "讯息飞鸟", Category: "fun", Keywords: "swift sky animal 鸟 飞鸟"},
	{ID: "whale", Label: "深海鲸鱼", Category: "fun", Keywords: "deep ocean animal 鲸鱼 海洋"},
	{ID: "ghost", Label: "幽灵极客", Category: "fun", Keywords: "fun spooky 幽灵 极客"},
	{ID: "coffee", Label: "咖啡搭档", Category: "fun", Keywords: "cafe chill 咖啡 搭档"},
	{ID: "crown", Label: "首席专家", Category: "fun", Keywords: "king vip lead 皇冠 首席"},
	{ID: "flame", Label: "高能冲刺", Category: "fun", Keywords: "fire hot fast 火焰 冲刺"},
	{ID: "gem", Label: "精选珍宝", Category: "fun", Keywords: "diamond jewel 宝石 钻石"},
	{ID: "trophy", Label: "冠军教练", Category: "fun", Keywords: "winner coach 奖杯 冠军"},
	{ID: "leaf", Label: "自然清新", Category: "fun", Keywords: "eco green calm 叶子 自然"},
	{ID: "gamepad", Label: "游戏策划", Category: "fun", Keywords: "game play fun 游戏 手柄"},
}

// KubaiRef formats a Kubai icon name as a stored Agent icon reference.
func KubaiRef(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return KubaiIconPrefix + name
}

// ParseKubaiRef extracts the Kubai icon name from a stored Agent icon string
// (e.g. "kubai:rocket" -> "rocket", true) when it resolves to a known Kubai icon.
func ParseKubaiRef(icon string) (string, bool) {
	name, ok := strings.CutPrefix(strings.TrimSpace(icon), KubaiIconPrefix)
	if !ok || name == "" {
		return "", false
	}
	if Kubai(name) == nil {
		return "", false
	}
	return name, true
}

// AgentKubaiLabel returns the friendly label for a Kubai icon reference or name.
func AgentKubaiLabel(icon string) string {
	name := strings.TrimPrefix(strings.TrimSpace(icon), KubaiIconPrefix)
	for _, p := range AgentKubaiPresets {
		if p.ID == name {
			return p.Label
		}
	}
	return name
}

// DrawKubaiAgentIcon renders an explicitly chosen Kubai Agent icon reference
// ("kubai:<name>"). Returns true if it drew the icon, or false when icon is not
// a valid Kubai icon reference.
//
// Large previews (size >= 40) are framed inside a soft tinted squircle badge so
// they match avatar proportions in Agent forms; compact marks render directly at
// size for crisp alignment alongside images and identicons.
func DrawKubaiAgentIcon(c *ui.Context, icon string, size float32, accent ui.Color, hovered bool) bool {
	name, ok := ParseKubaiRef(icon)
	if !ok {
		return false
	}
	ic := Kubai(name)
	if ic == nil {
		return false
	}
	if size >= 40 {
		iconSize := size * 0.62
		radius := size * 0.28
		bgAlpha := float32(0.11)
		borderAlpha := float32(0.24)
		if hovered {
			bgAlpha = 0.16
			borderAlpha = 0.42
		}
		ui.Box(c).Size(size, size).Shrink(0).Radius(radius).
			Background(accent.Alpha(bgAlpha)).Border(1, accent.Alpha(borderAlpha)).
			Center().Children(func() {
			ic.View(c, kubai.Options{
				Size:    iconSize,
				Color:   accent,
				Variant: kubai.Color,
				Hovered: hovered,
			})
		})
		return true
	}
	ic.View(c, kubai.Options{
		Size:     size,
		Color:    accent,
		Variant:  kubai.Color,
		Hovered:  hovered,
		NoShadow: size <= 18,
	}).Shrink(0)
	return true
}

// kubaiAgentExtra maps additional persona icons beyond core UI icons.
func kubaiAgentExtra(name string) *kubai.Icon {
	switch name {
	case "bot-heart":
		return kubai.BotHeart()
	case "lightbulb":
		return kubai.Lightbulb()
	case "atom":
		return kubai.Atom()
	case "astronaut":
		return kubai.Astronaut()
	case "ufo":
		return kubai.Ufo()
	case "bug":
		return kubai.Bug()
	case "cpu":
		return kubai.CPU()
	case "workflow":
		return kubai.Workflow()
	case "shield-check":
		return kubai.ShieldCheck()
	case "rocket":
		return kubai.Rocket()
	case "feather":
		return kubai.Feather()
	case "camera":
		return kubai.Camera()
	case "music":
		return kubai.Music()
	case "headphones":
		return kubai.Headphones()
	case "video":
		return kubai.Video()
	case "graduation-cap":
		return kubai.GraduationCap()
	case "microscope":
		return kubai.Microscope()
	case "telescope":
		return kubai.Telescope()
	case "scale":
		return kubai.Scale()
	case "briefcase":
		return kubai.Briefcase()
	case "target":
		return kubai.Target()
	case "mail":
		return kubai.Mail()
	case "megaphone":
		return kubai.Megaphone()
	case "cat":
		return kubai.Cat()
	case "dog":
		return kubai.Dog()
	case "bird":
		return kubai.Bird()
	case "whale":
		return kubai.Whale()
	case "ghost":
		return kubai.Ghost()
	case "coffee":
		return kubai.Coffee()
	case "crown":
		return kubai.Crown()
	case "flame":
		return kubai.Flame()
	case "gem":
		return kubai.Gem()
	case "trophy":
		return kubai.Trophy()
	case "leaf":
		return kubai.Leaf()
	case "gamepad":
		return kubai.Gamepad()
	}
	return nil
}
