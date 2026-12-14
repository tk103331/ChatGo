package webui

import (
	"context"
	"encoding/json"
	"sync"

	"chatgo/pkg/models"
)

// RuntimeState is the live state of one desktop runtime rather than of a
// single HTTP listener: running turns, the event stream, external protocol
// thread mappings and terminal sessions. The browser server and the relay's
// loopback server share one state, so a conversation has one authoritative
// run no matter which endpoint (or phone) started it, while each server keeps
// its own listener, token and access checks.
type RuntimeState struct {
	mu      sync.Mutex
	runs    map[string]*runState
	clients int

	events *EventHub

	externalMu      sync.Mutex
	externalThreads map[string]string

	termMu    sync.Mutex
	terminals *TerminalManager
}

// NewRuntimeState creates one isolated set of live runtime state.
func NewRuntimeState() *RuntimeState {
	return &RuntimeState{
		runs:            map[string]*runState{},
		events:          newEventHub(),
		externalThreads: map[string]string{},
	}
}

func (st *RuntimeState) acquire() {
	st.mu.Lock()
	st.clients++
	st.mu.Unlock()
}

// release detaches one server and returns the terminal manager to close when
// the last server using this state has gone away.
func (st *RuntimeState) release() *TerminalManager {
	st.mu.Lock()
	if st.clients > 0 {
		st.clients--
	}
	last := st.clients == 0
	st.mu.Unlock()
	if !last {
		return nil
	}
	st.termMu.Lock()
	terminals := st.terminals
	st.terminals = nil
	st.termMu.Unlock()
	return terminals
}

func (st *RuntimeState) getRun(id string) *runState {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.runs[id]
}

// addRun registers rs unless the conversation already has a live run.
func (st *RuntimeState) addRun(rs *runState) bool {
	id := rs.sessionID()
	if id == "" {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.runs[id] != nil {
		return false
	}
	st.runs[id] = rs
	return true
}

// removeRun removes rs only when it is still the registered run.
func (st *RuntimeState) removeRun(rs *runState) {
	id := rs.sessionID()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.runs[id] == rs {
		delete(st.runs, id)
	}
}

func (st *RuntimeState) runList() []*runState {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]*runState, 0, len(st.runs))
	for _, rs := range st.runs {
		out = append(out, rs)
	}
	return out
}

func (st *RuntimeState) anyRun(match func(*runState) bool) bool {
	for _, rs := range st.runList() {
		if match(rs) {
			return true
		}
	}
	return false
}

// SessionLease reserves one conversation for a turn owned by the desktop
// window. Web and phone listeners see it as running, refuse to start another
// turn, and can cancel it through cancel; Release ends the reservation.
type SessionLease struct {
	state *RuntimeState
	rs    *runState
	once  sync.Once
}

// ReserveSession claims id for a desktop turn unless another run is active.
func (st *RuntimeState) ReserveSession(id string, cancel context.CancelFunc) (*SessionLease, bool) {
	if id == "" {
		return nil, false
	}
	rs := &runState{busyID: id, cancel: cancel, done: make(chan struct{})}
	if !st.addRun(rs) {
		return nil, false
	}
	return &SessionLease{state: st, rs: rs}, true
}

// Sync publishes a snapshot of the desktop-owned conversation, so Web and
// phone readers see the live reply without waiting for the desktop to save.
// The snapshot is marshalled before taking the run lock, on the caller's
// thread; the conversation itself is never exposed to another goroutine.
func (l *SessionLease) Sync(conv *models.Conversation) {
	if l == nil || conv == nil {
		return
	}
	data, err := json.Marshal(conv)
	if err != nil {
		return
	}
	summary := summarize(conv, true)
	l.rs.mu.Lock()
	l.rs.busySnap = data
	l.rs.busySummary = &summary
	l.rs.mu.Unlock()
}

// Release ends the reservation. It is safe to call more than once.
func (l *SessionLease) Release() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		close(l.rs.done)
		l.state.removeRun(l.rs)
	})
}

// Running reports whether a conversation currently has a live run.
func (st *RuntimeState) Running(id string) bool {
	return id != "" && st.getRun(id) != nil
}

// Cancel asks the active run of id to stop; it reports whether one existed.
func (st *RuntimeState) Cancel(id string) bool {
	rs := st.getRun(id)
	if rs == nil {
		return false
	}
	if rs.cancel != nil {
		rs.cancel()
	}
	return true
}

// Publish sends one change event to every attached listener.
func (st *RuntimeState) Publish(typ, sessionID, turnID string, data any) {
	st.publish(typ, sessionID, turnID, data)
}

func (st *RuntimeState) publish(typ, sessionID, turnID string, data any) {
	if st.events != nil {
		st.events.Publish(typ, sessionID, turnID, data)
	}
}

func (st *RuntimeState) threadConversation(key string) string {
	if key == "" {
		return ""
	}
	st.externalMu.Lock()
	defer st.externalMu.Unlock()
	return st.externalThreads[key]
}

func (st *RuntimeState) bindThread(key, convID string) {
	if key == "" || convID == "" {
		return
	}
	st.externalMu.Lock()
	st.externalThreads[key] = convID
	st.externalMu.Unlock()
}

func (st *RuntimeState) terminalManager(resolve func(string) (string, error)) *TerminalManager {
	st.termMu.Lock()
	defer st.termMu.Unlock()
	if st.terminals == nil {
		st.terminals = NewTerminalManager(resolve)
	}
	return st.terminals
}
