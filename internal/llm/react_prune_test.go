package llm

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestPruneOldToolImagesKeepsLatestAndPreservesUserImages(t *testing.T) {
	b64 := "AAAA"
	makeImgTool := func(label string) *schema.Message {
		return &schema.Message{
			Role: schema.Tool,
			UserInputMultiContent: []schema.MessageInputPart{
				{Type: schema.ChatMessagePartTypeText, Text: label},
				{Type: schema.ChatMessagePartTypeImageURL, Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{Base64Data: &b64, MIMEType: "image/jpeg"},
				}},
			},
		}
	}
	userImg := &schema.Message{
		Role: schema.User,
		UserInputMultiContent: []schema.MessageInputPart{
			{Type: schema.ChatMessagePartTypeText, Text: "look at this"},
			{Type: schema.ChatMessagePartTypeImageURL, Image: &schema.MessageInputImage{
				MessagePartCommon: schema.MessagePartCommon{Base64Data: &b64, MIMEType: "image/png"},
			}},
		},
	}

	msgs := []*schema.Message{
		userImg,
		makeImgTool("shot-1"),
		makeImgTool("shot-2"),
		makeImgTool("shot-3"),
		makeImgTool("shot-4"),
	}

	pruned := pruneOldToolImages(msgs, 2)
	if !messageHasImage(pruned[0]) {
		t.Fatal("user image must never be pruned")
	}
	if messageHasImage(pruned[1]) || messageHasImage(pruned[2]) {
		t.Fatal("older tool screenshots should be pruned")
	}
	if !messageHasImage(pruned[3]) || !messageHasImage(pruned[4]) {
		t.Fatal("latest 2 tool screenshots should be retained")
	}
	// Original messages must not be mutated.
	if !messageHasImage(msgs[1]) {
		t.Fatal("input slice message was mutated in place")
	}
	if got := pruned[1].UserInputMultiContent[0].Text; got != "shot-1" {
		t.Fatalf("text part lost: %q", got)
	}
	if got := pruned[1].UserInputMultiContent[1].Text; got != prunedToolImageNote {
		t.Fatalf("expected pruned note, got %q", got)
	}
}
