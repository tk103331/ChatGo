package ui

import (
	"log"
	"strings"

	"chatgo/internal/msgindex"
	"chatgo/internal/ui/kit"
	"chatgo/pkg/models"
)

// messageIndex returns the FTS index, opening the default database lazily.
func (cw *ChatWindow) messageIndex() *msgindex.Index {
	if cw.msgIndex != nil {
		return cw.msgIndex
	}
	ix, err := msgindex.OpenDefault()
	if err != nil {
		log.Printf("[msgindex] open: %v", err)
		return nil
	}
	cw.msgIndex = ix
	return ix
}

// startMessageIndex indexes every loaded conversation in the background once
// on startup.
func (cw *ChatWindow) startMessageIndex() {
	ix := cw.messageIndex()
	if ix == nil {
		return
	}
	convs := make([]models.Conversation, 0, len(cw.convs)+len(cw.taskConvs))
	all, err := cw.convManager.ListConversations()
	if err == nil && len(all) > 0 {
		convs = all
	} else {
		convs = append(convs, cw.convs...)
		convs = append(convs, cw.taskConvs...)
	}
	if err := ix.SyncAll(convs); err != nil {
		log.Printf("[msgindex] sync: %v", err)
		return
	}
	cw.msgIndexReady.Store(true)
}

// indexConversationAsync updates one conversation's index rows. Keeping it
// synchronous avoids a background writer racing conversation deletion or
// process/test shutdown; indexing one conversation is a small SQLite write.
func (cw *ChatWindow) indexConversationAsync(conv *models.Conversation) {
	if conv == nil || cw.convManager == nil {
		return
	}
	ix := cw.messageIndex()
	if ix == nil {
		return
	}
	if err := ix.IndexConversation(conv); err != nil {
		log.Printf("[msgindex] index %s: %v", conv.ID, err)
	}
}

func (cw *ChatWindow) removeConversationIndex(convID string) {
	ix := cw.messageIndex()
	if ix == nil || convID == "" {
		return
	}
	_ = ix.RemoveConversation(convID)
}

// indexedSearchHits queries the FTS index and maps hits to loaded
// conversations. ok is false when the index is not ready or fails, so the
// caller can fall back to the in-memory scan.
func (cw *ChatWindow) indexedSearchHits(query string) ([]kit.ConversationSearchHit, bool) {
	ix := cw.msgIndex
	if ix == nil || !cw.msgIndexReady.Load() {
		return nil, false
	}
	hits, err := ix.Search(query, 30)
	if err != nil {
		return nil, false
	}
	byID := make(map[string]models.Conversation, len(cw.convs)+len(cw.taskConvs))
	for _, c := range cw.convs {
		byID[c.ID] = c
	}
	for _, c := range cw.taskConvs {
		byID[c.ID] = c
	}
	out := make([]kit.ConversationSearchHit, 0, len(hits))
	for _, h := range hits {
		c, ok := byID[h.ConvID]
		if !ok {
			continue
		}
		var snip string
		if !h.Title {
			snip = hitSnippet(h.Text, query)
		}
		out = append(out, kit.ConversationSearchHit{ID: c.ID, Title: c.Title, Snippet: snip})
	}
	return out, true
}

func hitSnippet(text, q string) string {
	low := strings.ToLower(text)
	if strings.Contains(low, strings.ToLower(q)) {
		return snippet(text, strings.ToLower(q))
	}
	if r := []rune(text); len(r) > 120 {
		text = string(r[:120]) + "…"
	}
	return quotePreview(text)
}
