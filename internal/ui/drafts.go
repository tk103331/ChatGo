package ui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	mcore "chatgo/internal/ui/uikit"
)

var draftSaveDelay = 500 * time.Millisecond

const draftSchemaVersion = 1

// Store references without copying message contents into the draft file.
type draftRef struct {
	Index int    `json:"index"`
	ID    string `json:"id"`
}

type draftFrame struct {
	owner, text, home string
	quote             draftRef
}

func (cw *ChatWindow) draftOwner() string {
	if cw.cur != nil {
		return cw.cur.ID
	}
	return ""
}

func (cw *ChatWindow) currentDraftFrame() draftFrame {
	id := cw.draftOwner()
	q := cw.draftQuotes[id]
	return draftFrame{id, cw.draft, cw.create.draft, draftRef{q.index, q.id}}
}

// A switch stores even an empty draft. A missing entry therefore means the
// originating chat was deleted while the dialog or command was running.
func (cw *ChatWindow) updateChatDraft(id string, edit func(*string)) bool {
	if id == "" {
		return false
	}
	if id == cw.draftOwner() {
		edit(&cw.draft)
	} else if text, ok := cw.drafts[id]; ok {
		edit(&text)
		cw.drafts[id] = text
	} else {
		return false
	}
	cw.flushDrafts()
	cw.invalidate()
	return true
}

func (cw *ChatWindow) appendDraftResult(id, text string) bool {
	return text != "" && cw.updateChatDraft(id, func(draft *string) {
		if strings.TrimSpace(*draft) == "" {
			*draft = text
		} else {
			*draft = strings.TrimRight(*draft, "\n") + "\n\n" + text
		}
	})
}

func (cw *ChatWindow) hasDraft(id string) bool {
	if _, ok := cw.draftQuotes[id]; ok {
		return true
	}
	if id == cw.draftOwner() {
		return cw.draft != ""
	}
	return cw.drafts[id] != ""
}

type storedDrafts struct {
	Quotes        map[string]draftRef `json:"quotes,omitempty"`
	Version       int                 `json:"version"`
	Conversations map[string]string   `json:"conversations,omitempty"`
	NewChat       string              `json:"new_chat,omitempty"`
}

// defaultDraftPath keeps drafts beside the rest of ChatGo's local state.
func defaultDraftPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".chatgo", "drafts.json")
}

func (cw *ChatWindow) loadDrafts() {
	if cw.draftPath == "" {
		return
	}
	data, err := os.ReadFile(cw.draftPath)
	if err != nil {
		if !os.IsNotExist(err) {
			cw.draftPath = ""
			cw.toastErrorDetail("无法读取草稿，已暂停自动保存", err.Error())
		}
		return
	}
	var st storedDrafts
	if err := json.Unmarshal(data, &st); err != nil {
		// A damaged draft file must not stop the app from starting. The next
		// edit will replace it with a valid snapshot.
		return
	}
	if st.Version != draftSchemaVersion {
		cw.draftPath = "" // Leave newer formats intact.
		cw.toast("草稿格式不兼容，已暂停自动保存", mcore.SeverityWarning)
		return
	}
	if len(st.Quotes) > 0 {
		cw.draftQuotes = make(map[string]chatQuote, len(st.Quotes))
		for id, ref := range st.Quotes {
			if id != "" && ref.ID != "" && ref.Index >= 0 {
				cw.draftQuotes[id] = chatQuote{index: ref.Index, id: ref.ID}
			}
		}
	}
	if len(st.Conversations) > 0 {
		cw.drafts = make(map[string]string, len(st.Conversations))
		for id, text := range st.Conversations {
			if id != "" && text != "" {
				cw.drafts[id] = text
			}
		}
	}
	cw.create.draft = st.NewChat
	cw.draftFrame = cw.currentDraftFrame()
	cw.draftMu.Lock()
	cw.draftSaved = append([]byte(nil), data...)
	cw.draftMu.Unlock()
}

// encodeDrafts snapshots the active composer together with per-conversation
// and new-chat drafts. The active conversation's text is authoritative: an
// emptied composer removes its stored entry instead of resurrecting it.
func (cw *ChatWindow) encodeDrafts() []byte {
	st := storedDrafts{
		Quotes:        make(map[string]draftRef, len(cw.draftQuotes)),
		Version:       draftSchemaVersion,
		Conversations: make(map[string]string, len(cw.drafts)+1),
	}
	for id, q := range cw.draftQuotes {
		if q.id != "" {
			st.Quotes[id] = draftRef{q.index, q.id}
		}
	}
	for id, text := range cw.drafts {
		if id != "" && text != "" {
			st.Conversations[id] = text
		}
	}
	if cw.cur != nil {
		if cw.draft != "" {
			st.Conversations[cw.cur.ID] = cw.draft
		} else {
			delete(st.Conversations, cw.cur.ID)
		}
	}
	if cw.create.draft != "" {
		st.NewChat = cw.create.draft
	}
	data, _ := json.MarshalIndent(st, "", "  ")
	return append(data, '\n')
}

// scheduleDraftSave debounces writes while the user types. The snapshot is
// encoded on the UI thread so timer goroutines never read chat state.
func (cw *ChatWindow) scheduleDraftSave() {
	// Background updates flush explicitly. Skip encoding all chats on idle frames.
	frame := cw.currentDraftFrame()
	if cw.draftPath == "" || cw.draftFrame == frame {
		return
	}
	cw.draftFrame = frame
	payload := cw.encodeDrafts()
	cw.draftMu.Lock()
	defer cw.draftMu.Unlock()
	cw.draftSeq++
	seq := cw.draftSeq
	if cw.draftTimer != nil {
		cw.draftTimer.Stop()
		cw.draftTimer = nil
	}
	if bytes.Equal(payload, cw.draftSaved) {
		return
	}
	cw.draftTimer = time.AfterFunc(draftSaveDelay, func() {
		cw.draftMu.Lock()
		if cw.draftSeq != seq {
			cw.draftMu.Unlock()
			return
		}
		err := cw.writeDraftsLocked(payload)
		cw.draftTimer = nil
		cw.draftMu.Unlock()
		if err != nil {
			cw.postMain(func() {
				// A newer edit or a successful manual save supersedes this warning.
				if cw.draftSeq == seq {
					cw.draftSaveWarning()
				}
			})
		}
	})
}

func (cw *ChatWindow) draftSaveWarning() {
	cw.toastWithAction("草稿保存失败，请检查磁盘空间和写入权限", mcore.SeverityWarning, "重试保存", cw.flushDrafts)
}

// flushDrafts writes the current snapshot now, for switches, sends, deletion
// and application shutdown where a pending debounce would be too late.
func (cw *ChatWindow) flushDrafts() {
	if cw.draftPath == "" {
		return
	}
	cw.draftFrame = cw.currentDraftFrame()
	payload := cw.encodeDrafts()
	cw.draftMu.Lock()
	if cw.draftTimer != nil {
		cw.draftTimer.Stop()
		cw.draftTimer = nil
	}
	cw.draftSeq++
	err := cw.writeDraftsLocked(payload)
	cw.draftMu.Unlock()
	if err != nil {
		cw.draftSaveWarning()
	}
}

func (cw *ChatWindow) writeDraftsLocked(payload []byte) error {
	if bytes.Equal(payload, cw.draftSaved) {
		return nil
	}
	dir := filepath.Dir(cw.draftPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".drafts-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpName, cw.draftPath); err != nil {
		return err
	}
	cw.draftSaved = append(cw.draftSaved[:0], payload...)
	return nil
}
