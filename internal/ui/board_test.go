package ui

import (
	"path/filepath"
	"testing"

	"chatgo/internal/board"
	"chatgo/pkg/models"
)

func TestBoardCardMovesToReviewOnReply(t *testing.T) {
	cw := testWindow()
	store := board.NewStore(filepath.Join(t.TempDir(), "board.json"))
	cw.board.store = store
	card, err := store.AddCard("task", "do it", "/work", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Move(card.ID, board.ColumnDoing); err != nil {
		t.Fatal(err)
	}
	cw.board.loaded = true
	conv := &models.Conversation{ID: "c1", CardID: card.ID}
	msg := &models.Message{ID: "m1", Role: "assistant", Content: "完成了一部分工作"}
	cw.syncBoardCardOnReply(conv, msg, nil, false)
	cards, _ := store.Load()
	if len(cards.Cards) != 1 || cards.Cards[0].Column != board.ColumnReview {
		t.Fatalf("card should move to review: %+v", cards)
	}
	if cards.Cards[0].LastReply == "" || cards.Cards[0].ConvID != "c1" {
		t.Fatalf("card metadata not updated: %+v", cards.Cards[0])
	}
}
