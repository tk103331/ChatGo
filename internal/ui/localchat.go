package ui

import (
	"context"
	"fmt"

	"chatgo/internal/llm"
)

// chatLocal runs one turn through whichever local client was built, keeping
// the precedence (React, plain, group) in one place for every entry point:
// desktop chat, rooms, quick tasks, scheduled tasks, channels and Web.
func chatLocal(ctx context.Context, client *llm.Client, react *llm.ReactClient, group *llm.GroupClient, groupReact *llm.GroupReactClient, messages []llm.ChatMessage, onChunk func(string), onTool llm.ToolCallCallback, onReasoning ...func(string)) (*llm.ChatResponse, error) {
	switch {
	case groupReact != nil:
		return groupReact.Chat(ctx, messages, onChunk, onTool, onReasoning...)
	case react != nil:
		return react.Chat(ctx, messages, onChunk, onTool, onReasoning...)
	case group != nil:
		return group.Chat(ctx, messages, onChunk, onReasoning...)
	case client != nil:
		return client.Chat(ctx, messages, onChunk, onReasoning...)
	default:
		return nil, fmt.Errorf("尚未配置模型")
	}
}
