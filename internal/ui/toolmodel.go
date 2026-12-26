package ui

import (
	"context"
	"log"
	"strings"

	"chatgo/internal/config"
	"chatgo/internal/llm"
	usagestore "chatgo/internal/usage"
	"chatgo/pkg/models"
)

// usageDB returns the auxiliary usage store, opening the default database
// lazily. Tests may assign cw.usageStore directly.
func (cw *ChatWindow) usageDB() *usagestore.Store {
	if cw.usageStore != nil {
		return cw.usageStore
	}
	st, err := usagestore.OpenDefault()
	if err != nil {
		log.Printf("[usage] open: %v", err)
		return nil
	}
	cw.usageStore = st
	return st
}

// recordAuxUsage stores one auxiliary model call's token usage.
func (cw *ChatWindow) recordAuxUsage(purpose string, conv *models.Conversation, provider, model string, resp *llm.ChatResponse) {
	if resp == nil {
		return
	}
	convID := ""
	if conv != nil {
		convID = conv.ID
	}
	if st := cw.usageDB(); st != nil {
		_ = st.Record(usagestore.Entry{
			Purpose: purpose, Provider: provider, Model: model, ConversationID: convID,
			Input: resp.PromptTokens, Output: resp.CompletionTokens,
			Cached: resp.CachedTokens, Reasoning: resp.ReasoningTokens,
		})
	}
}

// toolChatTarget resolves the tool model (config.tool_model) to a plain chat
// call. It falls back to the conversation's own provider/model when unset or
// unusable.
func (cw *ChatWindow) toolChatTarget(conv *models.Conversation) (chat func(context.Context, []llm.ChatMessage) (*llm.ChatResponse, error), providerName, modelName string, ok bool) {
	ref := ""
	if cw.cfg != nil {
		ref = strings.TrimSpace(cw.cfg.ToolModel)
	}
	providerName, modelName = turnProvider(conv), turnModel(conv)
	if providerName == "" {
		providerName = cw.provider
	}
	if modelName == "" {
		modelName = cw.model
	}
	if ref != "" {
		if p, m := splitModelRef(ref); p != "" || m != "" {
			if p != "" {
				providerName = p
			}
			if m != "" {
				modelName = m
			}
		}
	}
	if cw.cfg == nil {
		return nil, providerName, modelName, false
	}
	if g, isGroup := cw.cfg.FindProviderGroup(providerName); isGroup {
		gc, err := llm.NewGroupClient(g, cw.cfg.Providers, cw.middlewares()...)
		if err != nil || gc == nil {
			return nil, providerName, modelName, false
		}
		return gc.ChatNonBlocking, providerName, modelName, true
	}
	provider, found := cw.findProvider(providerName)
	if !found {
		provider, found = cw.firstEnabled()
	}
	if !found {
		return nil, providerName, modelName, false
	}
	if modelName != "" {
		provider.Model = modelName
	}
	client, err := llm.NewClient(provider, cw.middlewares()...)
	if err != nil || client == nil {
		return nil, providerName, modelName, false
	}
	return client.ChatNonBlocking, provider.Name, provider.Model, true
}

// auxChat runs one non-streaming auxiliary request (title, summary, ...)
// using the tool model when configured, and records its usage.
func (cw *ChatWindow) auxChat(ctx context.Context, purpose string, conv *models.Conversation, msgs []llm.ChatMessage) (*llm.ChatResponse, error) {
	chat, providerName, modelName, ok := cw.toolChatTarget(conv)
	if !ok || chat == nil {
		return nil, errNoAuxModel
	}
	resp, err := chat(ctx, msgs)
	if err != nil {
		return nil, err
	}
	cw.recordAuxUsage(purpose, conv, providerName, modelName, resp)
	return resp, nil
}

type auxModelError struct{}

func (auxModelError) Error() string { return "没有可用的辅助模型" }

var errNoAuxModel = auxModelError{}

// modelCapability resolves a model's capability, including the provider's
// ContextWindow override.
func (cw *ChatWindow) modelCapability(providerName, modelName string) config.ModelCapabilityInfo {
	info := config.ModelCapabilityInfo{}
	if cw.cfg != nil {
		info = cw.cfg.LookupModelCapability(providerName, modelName)
		if p, ok := cw.findProvider(providerName); ok && p.ContextWindow > 0 {
			info.ContextWindow = p.ContextWindow
		}
	}
	return info
}
