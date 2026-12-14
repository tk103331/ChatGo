package ui

import (
	"context"
	"strings"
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
		cw.unmarkQuickReply(id)
		delete(cw.streams, id)
		cw.releaseLocalRun(s.convID)
	}
	// ACP prompts run without a context of their own; ask the CLI to stop
	// the turn, which makes Prompt return so the reply is saved.
	cw.acpCancelConv(convID)
}

// cancelConvStreams stops a conversation's run wherever it lives: first the
// desktop streams, then a Web/phone-owned run in the shared state.
func (cw *ChatWindow) cancelConvStreams(convID string) {
	cw.stopLocalRun(convID)
	if _, local := cw.localRuns[convID]; !local {
		cw.runtimeState().Cancel(convID)
	}
}
