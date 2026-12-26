package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"chatgo/internal/channel"
)

const maxChannelTargets = 30

// Only destination metadata belongs in the picker. In particular, never
// serialize the inbound message, its sender in a group, or its reply token.
type channelTarget struct {
	ID   string    `json:"id"`
	Name string    `json:"name,omitempty"`
	Kind string    `json:"kind,omitempty"`
	Seen time.Time `json:"seen"`
}

// Drivers may receive messages before the UI thread is available. Keep this
// cache separate so receiving a message doesn't rewrite the configuration.
type channelTargets struct {
	mu        sync.Mutex
	path      string
	byChannel map[string][]channelTarget
}

func loadChannelTargets() *channelTargets {
	t := &channelTargets{byChannel: make(map[string][]channelTarget)}
	home, err := os.UserHomeDir()
	if err != nil {
		return t
	}
	t.path = filepath.Join(home, ".chatgo", "channel-targets.json")
	var saved map[string][]channelTarget
	if b, err := os.ReadFile(t.path); err == nil && json.Unmarshal(b, &saved) == nil && saved != nil {
		t.byChannel = saved
	}
	return t
}

func (t *channelTargets) recent(channelID string) []channelTarget {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.byChannel[channelID])
}

func (t *channelTargets) remember(channelID string, in channel.Inbound) bool {
	id := strings.TrimSpace(in.ChatID)
	if channelID == "" || id == "" || in.FromBot || strings.TrimSpace(in.Text) == "" {
		return false
	}
	item := channelTarget{
		ID: id, Kind: in.ChatType, Name: truncate(strings.Join(strings.Fields(in.ChatName), " "), 80),
		Seen: time.Now().Truncate(time.Minute),
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	list := t.byChannel[channelID]
	if i := slices.IndexFunc(list, func(v channelTarget) bool { return v.ID == id }); i >= 0 {
		if item.Name == "" {
			item.Name = list[i].Name
		}
		if item.Kind == "" {
			item.Kind = list[i].Kind
		}
		if i == 0 && list[i] == item {
			return false
		}
		list = slices.Delete(list, i, i+1)
	}
	t.byChannel[channelID] = append([]channelTarget{item}, list[:min(len(list), maxChannelTargets-1)]...)
	t.save()
	return true
}

func (t *channelTargets) forget(channelID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.byChannel[channelID]; ok {
		delete(t.byChannel, channelID)
		t.save()
	}
}

// A write failure only affects history after restart. Keep the picker working.
func (t *channelTargets) save() {
	if t.path == "" || os.MkdirAll(filepath.Dir(t.path), 0700) != nil {
		return
	}
	b, err := json.Marshal(t.byChannel)
	if err != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(t.path), ".channel-targets-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), t.path)
	}
}
