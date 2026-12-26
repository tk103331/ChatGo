package ui

import (
	"context"
	"strings"
	"time"

	"chatgo/pkg/models"
)

// authorNameOf is the display name of a conversation-agent reference
// ("agent:Name", "acp:Name", "a2a:Name", "app:Name", or "" for the built-in
// chat). It is stamped onto a reply so the bubble and a group prompt can name
// the author without resolving the reference again later, by which time the
// agent may have been renamed or deleted.
func authorNameOf(agent string) string {
	switch {
	case strings.HasPrefix(agent, "agent:"):
		return strings.TrimPrefix(agent, "agent:")
	case strings.HasPrefix(agent, "acp:"):
		return strings.TrimPrefix(agent, "acp:")
	case strings.HasPrefix(agent, "a2a:"):
		return strings.TrimPrefix(agent, "a2a:")
	case strings.HasPrefix(agent, "agui:"):
		return strings.TrimPrefix(agent, "agui:")
	case strings.HasPrefix(agent, "app:"):
		if a, ok := appByID(strings.TrimPrefix(agent, "app:")); ok {
			return a.Title
		}
		return strings.TrimPrefix(agent, "app:")
	default:
		return chatAgentName
	}
}

// streamState is one reply being written. It is keyed in ChatWindow.streams
// by the id of the message it fills in, because a group conversation answers
// one turn with several replies at once and each needs its own cancel.
type streamState struct {
	convID string
	cancel context.CancelFunc
	conv   *models.Conversation
	index  int
}

// beginReply binds a desktop reply to the live conversation. Its caller
// already reserved this conversation before appending the placeholder.
func (cw *ChatWindow) beginReply(conv *models.Conversation, index int, cancel context.CancelFunc) {
	id := conv.Messages[index].ID
	cw.beginStream(conv.ID, id, cancel)
	s := cw.streams[id]
	s.conv, s.index = conv, index
	cw.syncLocalRun(conv)
	cw.releaseLocalRun(conv.ID)
}

// A stopped reply can have callbacks queued behind a retry at the same index.
// Resolve their destination by the original ID on the main thread.
func (cw *ChatWindow) activeReply(id string) *models.Message {
	s := cw.streams[id]
	if s == nil || s.conv == nil || s.index >= len(s.conv.Messages) || s.conv.Messages[s.index].ID != id {
		return nil
	}
	return &s.conv.Messages[s.index]
}

func (cw *ChatWindow) liveConversation(id string) *models.Conversation {
	for _, s := range cw.streams {
		if s.convID == id && s.conv != nil {
			return s.conv
		}
	}
	return nil
}

func recordReplyEnd(conv *models.Conversation, m *models.Message, err error, stopped bool) {
	m.Stopped = stopped
	m.Streaming = false
	if err != nil && !stopped {
		if strings.TrimSpace(m.Content) == "" {
			// Preserve the existing empty-error format for older readers.
			m.Content = "⚠️ " + err.Error()
		} else {
			m.ReplyError = err.Error()
		}
	}
	if t := turnOf(conv, m.ID); t != nil {
		t.Assistant, t.EndedAt = m.Content, time.Now()
	}
}

func (cw *ChatWindow) finishReply(conv *models.Conversation, m *models.Message, err error, stopped bool) {
	recordReplyEnd(conv, m, err, stopped)
	_ = cw.convManager.SaveConversation(conv)
	cw.indexConversationAsync(conv)
	cw.syncBoardCardOnReply(conv, m, err, stopped)
	cw.endStream(m.ID)
	cw.reloadConvs()
	cw.invalidate()
	if !stopped {
		cw.notifySessionComplete(conv, m.Content)
	}
}

// beginStream records that the reply filling msgID is running, and replaces
// any stream already keyed there. Every caller runs on the main thread, which
// is what makes the bare map access safe: streams is read while drawing and
// written from postMain callbacks, all on that one thread.
func (cw *ChatWindow) beginStream(convID, msgID string, cancel context.CancelFunc) bool {
	if cw.streams == nil {
		cw.streams = map[string]*streamState{}
	}
	old := cw.streams[msgID]
	if !cw.retainLocalRun(convID) {
		return false
	}
	if old != nil {
		if old.cancel != nil {
			old.cancel()
		}
		cw.releaseLocalRun(old.convID)
	}
	cw.streams[msgID] = &streamState{convID: convID, cancel: cancel}
	return true
}

// endStream forgets the reply filling msgID, without cancelling: the caller
// is the finishing stream itself.
func (cw *ChatWindow) endStream(msgID string) {
	cw.unmarkQuickReply(msgID)
	if s, ok := cw.streams[msgID]; ok {
		delete(cw.streams, msgID)
		cw.releaseLocalRun(s.convID)
	}
	cw.scheduleA2UIFlush()
}

// streamingMsg reports whether the reply filling msgID is still running.
func (cw *ChatWindow) streamingMsg(msgID string) bool {
	return cw.streams[msgID] != nil
}

// localStreamingConv reports whether the desktop itself has a stream in the
// conversation.
func (cw *ChatWindow) localStreamingConv(convID string) bool {
	if convID == "" {
		return false
	}
	for _, s := range cw.streams {
		if s.convID == convID {
			return true
		}
	}
	return false
}

// streamingConv reports whether a conversation is running anywhere: in this
// window or in a Web/phone listener sharing the RuntimeState.
func (cw *ChatWindow) streamingConv(convID string) bool {
	if convID == "" {
		return false
	}
	if cw.localStreamingConv(convID) {
		return true
	}
	return cw.runtimeState().Running(convID)
}

// streamingCur reports whether the conversation on screen has a running reply.
func (cw *ChatWindow) streamingCur() bool {
	if cw.cur == nil {
		return false
	}
	return cw.streamingConv(cw.cur.ID)
}

// cancelLocalStreams cancels the streams owned by this window, releasing
// their shared reservations as they leave the map.
func (cw *ChatWindow) cancelLocalStreams(convID string) {
	for id, s := range cw.streams {
		if s.convID != convID {
			continue
		}
		if s.cancel != nil {
			s.cancel()
		}
		if m := cw.activeReply(id); m != nil {
			cw.finishReply(s.conv, m, nil, true)
		} else {
			cw.endStream(id)
		}
	}
}

// cancelConvStreams stops a conversation's run wherever it lives: first the
// desktop streams, then a Web/phone-owned run in the shared state.
func (cw *ChatWindow) cancelConvStreams(convID string) {
	cw.stopLocalRun(convID)
	if _, local := cw.localRuns[convID]; !local {
		cw.runtimeState().Cancel(convID)
	}
}
