package ui

import (
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	mcore "chatgo/internal/ui/uikit"
)

// agentAvatar builds the current conversation agent's avatar for bubbles.
func (cw *ChatWindow) agentAvatar(c *mgo.Context) func() {
	if cw.cur == nil {
		return nil
	}
	switch {
	case strings.HasPrefix(cw.cur.Agent, "acp:"):
		name := strings.TrimPrefix(cw.cur.Agent, "acp:")
		return func() { cw.acpLeading(c, name, 28) }
	case strings.HasPrefix(cw.cur.Agent, "a2a:"), strings.HasPrefix(cw.cur.Agent, "agui:"):
		ref := cw.cur.Agent
		return func() { cw.remoteLeadingByRef(c, ref, 24) }
	case strings.HasPrefix(cw.cur.Agent, "agent:"):
		name := strings.TrimPrefix(cw.cur.Agent, "agent:")
		return func() { cw.agentMarkByName(c, name, 24) }
	default:
		return func() {
			icons.DrawKubaiBadge(c, chatAgentIcon, 26, 16, mcore.Tokens(c).Accent, true, false)
		}
	}
}
