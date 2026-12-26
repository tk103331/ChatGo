package webui

import (
	"errors"
	"net/http"
	"strings"
)

// PendingEntry is one pending question/approval shown by GET /api/pending.
type PendingEntry struct {
	SessionID   string          `json:"session_id"`
	Interaction InteractionInfo `json:"interaction"`
}

// DesktopPending is implemented by the embedded desktop runtime so external
// clients can list and answer the desktop's pending cards and manage approval
// grants through the same authenticated API.
type DesktopPending interface {
	PendingInteractions() []PendingEntry
	AnswerInteraction(sessionID, interactionID, answer string, canceled bool) error
	ApprovalGrants() []string
	RevokeApproval(name string) error
}

// SetDesktopPending wires the desktop pending bridge into the server.
func (s *Server) SetDesktopPending(p DesktopPending) { s.desktopPending = p }

// handleListPending returns every pending interaction from active runs and
// the desktop runtime.
func (s *Server) handleListPending(w http.ResponseWriter, r *http.Request) {
	out := make([]PendingEntry, 0)
	for _, rs := range s.state.runList() {
		if pi := rs.interaction(); pi != nil {
			out = append(out, PendingEntry{SessionID: rs.sessionID(), Interaction: *pi})
		}
	}
	if s.desktopPending != nil {
		out = append(out, s.desktopPending.PendingInteractions()...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"pending": out})
}

// handlePendingAnswer answers a pending interaction addressed by session id.
func (s *Server) handlePendingAnswer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeError(w, http.StatusBadRequest, errors.New("invalid session id"))
		return
	}
	var body struct {
		ID       string `json:"id"`
		Answer   string `json:"answer,omitempty"`
		OptionID string `json:"option_id,omitempty"`
		Canceled bool   `json:"canceled,omitempty"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if rs := s.getRun(id); rs != nil {
		rs.mu.Lock()
		p := rs.pending
		rs.mu.Unlock()
		if p != nil {
			if body.ID != "" && body.ID != p.info.ID {
				writeError(w, http.StatusConflict, errors.New("interaction has changed"))
				return
			}
			if p.info.Kind == "ask" {
				answer := strings.TrimSpace(body.Answer)
				if body.Canceled {
					answer = "用户取消了提问"
				}
				if answer == "" {
					writeError(w, http.StatusBadRequest, errors.New("answer is empty"))
					return
				}
				if err := rs.answer(p.info.ID, answer); err != nil {
					writeError(w, http.StatusConflict, err)
					return
				}
			} else if err := rs.decide(p.info.ID, PermissionDecision{OptionID: body.OptionID, Canceled: body.Canceled}); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
	}
	if s.desktopPending != nil {
		if err := s.desktopPending.AnswerInteraction(id, body.ID, body.Answer, body.Canceled); err != nil {
			writeError(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	writeError(w, http.StatusNotFound, errors.New("no pending interaction"))
}

func (s *Server) handleApprovalGrants(w http.ResponseWriter, r *http.Request) {
	grants := []string{}
	if s.desktopPending != nil {
		if g := s.desktopPending.ApprovalGrants(); g != nil {
			grants = g
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": grants})
}

func (s *Server) handleRevokeApproval(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if s.desktopPending == nil {
		writeError(w, http.StatusNotFound, errors.New("approval grants unavailable"))
		return
	}
	if err := s.desktopPending.RevokeApproval(name); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
