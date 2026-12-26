package ui

import (
	"log"
	"strings"

	"chatgo/internal/team"
)

// startTeamHost starts the shared-channel HTTP host when configured.
func (cw *ChatWindow) startTeamHost() {
	if cw.cfg == nil || !cw.cfg.Team.Enabled || !cw.cfg.Team.Host || cw.teamHost != nil {
		return
	}
	h, err := team.NewHost("", strings.TrimSpace(cw.cfg.Team.Name))
	if err != nil {
		log.Printf("[team] init host: %v", err)
		return
	}
	url, err := h.Start(cw.cfg.Team.Listen)
	if err != nil {
		log.Printf("[team] start host: %v", err)
		return
	}
	cw.teamHost = h
	log.Printf("[team] hosting %q on %s (use `chatgo team invite`)", h.State().Name, url)
}

// stopTeamHost stops the team host when running.
func (cw *ChatWindow) stopTeamHost() {
	if cw.teamHost != nil {
		_ = cw.teamHost.Close()
		cw.teamHost = nil
	}
}
