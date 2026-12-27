package ui

import (
	"log"
	"strings"
	"time"

	"chatgo/internal/backup"
)

// startAutoBackup periodically exports config/conversations to the configured
// directory (which may be synced by iCloud/Dropbox/OneDrive).
func (cw *ChatWindow) startAutoBackup() {
	if cw.cfg == nil || !cw.cfg.AutoBackup.Enabled || strings.TrimSpace(cw.cfg.AutoBackup.Dir) == "" {
		return
	}
	dir := cw.cfg.AutoBackup.Dir
	keep := cw.cfg.AutoBackup.Keep
	hours := cw.cfg.AutoBackup.IntervalHours
	if hours <= 0 {
		hours = 24
	}
	go func() {
		run := func() {
			src, err := backup.DefaultDir()
			if err != nil {
				log.Printf("[autobackup] %v", err)
				return
			}
			if _, err := backup.AutoBackupDir(src, dir, keep); err != nil {
				log.Printf("[autobackup] %v", err)
			}
		}
		run()
		t := time.NewTicker(time.Duration(hours) * time.Hour)
		defer t.Stop()
		for range t.C {
			run()
		}
	}()
}
