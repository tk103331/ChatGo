package llm

import "github.com/cloudwego/eino/schema"

// maxRetainedToolImages caps how many recent tool messages keep embedded
// screenshots in a multi-step ReAct loop (such as Computer Use), preventing
// quadratic vision-token growth while preserving all textual action history.
const maxRetainedToolImages = 2

const prunedToolImageNote = "[较早的截图已省略，请以最新截图为准]"

func pruneOldToolImages(msgs []*schema.Message, keep int) []*schema.Message {
	if keep < 0 || len(msgs) == 0 {
		return msgs
	}
	var imageToolIndices []int
	for i, m := range msgs {
		if m != nil && m.Role == schema.Tool && messageHasImage(m) {
			imageToolIndices = append(imageToolIndices, i)
		}
	}
	if len(imageToolIndices) <= keep {
		return msgs
	}
	pruneCount := len(imageToolIndices) - keep
	pruneSet := make(map[int]struct{}, pruneCount)
	for _, idx := range imageToolIndices[:pruneCount] {
		pruneSet[idx] = struct{}{}
	}
	out := make([]*schema.Message, len(msgs))
	copy(out, msgs)
	for idx := range pruneSet {
		out[idx] = stripMessageImages(msgs[idx])
	}
	return out
}

func messageHasImage(m *schema.Message) bool {
	for _, p := range m.UserInputMultiContent {
		if p.Type == schema.ChatMessagePartTypeImageURL || p.Image != nil {
			return true
		}
	}
	for _, p := range m.MultiContent {
		if p.Type == schema.ChatMessagePartTypeImageURL || p.ImageURL != nil {
			return true
		}
	}
	return false
}

func stripMessageImages(m *schema.Message) *schema.Message {
	cp := *m
	if len(m.UserInputMultiContent) > 0 {
		parts := make([]schema.MessageInputPart, 0, len(m.UserInputMultiContent))
		replaced := false
		for _, p := range m.UserInputMultiContent {
			if p.Type == schema.ChatMessagePartTypeImageURL || p.Image != nil {
				if !replaced {
					parts = append(parts, schema.MessageInputPart{
						Type: schema.ChatMessagePartTypeText,
						Text: prunedToolImageNote,
					})
					replaced = true
				}
				continue
			}
			parts = append(parts, p)
		}
		cp.UserInputMultiContent = parts
	}
	if len(m.MultiContent) > 0 {
		parts := make([]schema.ChatMessagePart, 0, len(m.MultiContent))
		replaced := false
		for _, p := range m.MultiContent {
			if p.Type == schema.ChatMessagePartTypeImageURL || p.ImageURL != nil {
				if !replaced {
					parts = append(parts, schema.ChatMessagePart{
						Type: schema.ChatMessagePartTypeText,
						Text: prunedToolImageNote,
					})
					replaced = true
				}
				continue
			}
			parts = append(parts, p)
		}
		cp.MultiContent = parts
	}
	return &cp
}
