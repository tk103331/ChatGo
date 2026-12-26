package ui

import (
	"time"

	"chatgo/internal/webui"
	"chatgo/pkg/models"
)

// localRunLease is the desktop's ref-counted ownership of one conversation's
// shared RuntimeState reservation. Several local streams (a group turn's
// members, or a pre-reserved turn before its stream starts) share the same
// lease so the conversation stays busy until the last one ends.
type localRunLease struct {
	refs        int
	state       *webui.RuntimeState
	lease       *webui.SessionLease
	lastPublish time.Time
	lastSave    time.Time
}

// retainLocalRun reserves convID in the shared runtime state, or increments
// the existing desktop hold. It returns false when another listener already
// owns the conversation.
func (cw *ChatWindow) retainLocalRun(convID string) bool {
	if convID == "" {
		return true
	}
	if cw.localRuns == nil {
		cw.localRuns = map[string]*localRunLease{}
	}
	if l := cw.localRuns[convID]; l != nil {
		l.refs++
		return true
	}
	st := cw.runtimeState()
	lease, ok := st.ReserveSession(convID, func() { cw.cancelLocalRun(convID) })
	if !ok {
		return false
	}
	cw.localRuns[convID] = &localRunLease{refs: 1, state: st, lease: lease}
	st.Publish("turn.started", convID, "", map[string]any{"running": true})
	return true
}

// releaseLocalRun drops one desktop hold and releases the shared reservation
// when no stream or room turn still needs it.
func (cw *ChatWindow) releaseLocalRun(convID string) {
	l := cw.localRuns[convID]
	if l == nil {
		return
	}
	l.refs--
	if l.refs > 0 {
		return
	}
	delete(cw.localRuns, convID)
	l.lease.Release()
	l.state.Publish("turn.finished", convID, "", map[string]any{"running": false})
}

// syncLocalRun throttles both the immutable snapshot Web/phone readers poll
// and the session.updated event that wakes them. It runs on the main thread,
// where the desktop owns the conversation.
func (cw *ChatWindow) syncLocalRun(conv *models.Conversation) {
	if conv == nil {
		return
	}
	l := cw.localRuns[conv.ID]
	if l == nil || l.lease == nil {
		return
	}
	now := time.Now()
	// Persist partial streaming content at most once a second so a crash
	// keeps nearly everything the model already produced.
	if cw.convManager != nil && (l.lastSave.IsZero() || now.Sub(l.lastSave) >= time.Second) {
		l.lastSave = now
		_ = cw.convManager.SaveConversation(conv)
	}
	if !l.lastPublish.IsZero() && now.Sub(l.lastPublish) < 200*time.Millisecond {
		return
	}
	l.lastPublish = now
	l.lease.Sync(conv)
	l.state.Publish("session.updated", conv.ID, "", map[string]any{"running": true})
}

// cancelLocalRun is the RuntimeState cancel callback. UI state may only be
// touched on the main thread, so it hops there when the request comes from a
// Web/phone listener.
func (cw *ChatWindow) cancelLocalRun(convID string) {
	cw.winMu.Lock()
	w := cw.window
	dispatch := cw.dispatch
	cw.winMu.Unlock()
	if w == nil && dispatch == nil {
		cw.stopLocalRun(convID)
		return
	}
	cw.postMain(func() { cw.stopLocalRun(convID) })
}

func (cw *ChatWindow) setLocalRunStop(convID string, stop func()) {
	if cw.localStops == nil {
		cw.localStops = map[string]func(){}
	}
	cw.localStops[convID] = stop
}

func (cw *ChatWindow) clearLocalRunStop(convID string) {
	delete(cw.localStops, convID)
}

// stopLocalRun cancels whichever desktop executor owns convID.
func (cw *ChatWindow) stopLocalRun(convID string) {
	if stop := cw.localStops[convID]; stop != nil {
		stop()
	}
	if cw.room.turnConv != nil && cw.room.turnConv.ID == convID {
		cw.stopRoomTurn()
	}
	cw.cancelLocalStreams(convID)
}
