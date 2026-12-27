package llm

import (
	"chatgo/internal/config"
	"chatgo/internal/netx"
	"chatgo/internal/providerauth"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino-ext/components/model/claude"
	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino-ext/components/model/gemini"
	"github.com/cloudwego/eino-ext/components/model/ollama"
	"github.com/cloudwego/eino-ext/components/model/qwen"
	"github.com/cloudwego/eino-ext/libs/acl/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"google.golang.org/genai"
)

// Client represents an LLM client using eino
type Client struct {
	provider config.Provider
	model    model.ChatModel
	// mws rewrites request messages, streamed deltas and the final response.
	// Empty keeps the plain client behaviour.
	mws MiddlewareChain
}

// NewClient creates a new LLM client using eino
func NewClient(provider config.Provider, mws ...Middleware) (*Client, error) {
	var chatModel model.ChatModel
	var err error

	ctx := context.Background()

	if provider.OAuth != nil {
		tok, err := providerauth.EnsureToken(ctx, &provider, nil)
		if err != nil {
			return nil, fmt.Errorf("模型「%s」的 OAuth 令牌不可用：%w", provider.Name, err)
		}
		provider.APIKey = tok
	}

	if err := provider.Validate(); err != nil {
		return nil, err
	}

	// A custom provider declares which protocol its endpoint speaks, so it is
	// built with the client for that protocol rather than its own type name.
	switch provider.EffectiveAPIType() {
	case config.ProviderTypeOpenAI, config.ProviderTypeCustom, config.ProviderTypeMagpie:
		// OpenAI, magpie and custom providers use OpenAI-compatible API
		cfg := &openai.Config{
			APIKey: provider.APIKey,
			Model:  provider.Model,
			// The shared proxy-aware client, unbounded so streams are not
			// cut off mid-answer.
			HTTPClient: netx.Client(0),
		}
		if provider.BaseURL != "" {
			cfg.BaseURL = provider.BaseURL
		} else if provider.Type == config.ProviderTypeMagpie {
			// An empty base URL would send the request to api.openai.com,
			// so the local gateway's own address stands in.
			cfg.BaseURL = config.MagpieBaseURL
		}
		client, err := openai.NewClient(ctx, cfg)
		if err != nil {
			return nil, setupError(provider, err)
		}
		chatModel = client

	case config.ProviderTypeAnthropic, config.ProviderTypeClaude:
		// Anthropic Claude
		cfg := &claude.Config{
			APIKey:     provider.APIKey,
			Model:      provider.Model,
			HTTPClient: netx.Client(0),
		}
		if provider.BaseURL != "" {
			cfg.BaseURL = &provider.BaseURL
		}
		chatModel, err = claude.NewChatModel(ctx, cfg)
		if err != nil {
			return nil, setupError(provider, err)
		}

	case config.ProviderTypeOllama:
		// Ollama - no APIKey needed
		cfg := &ollama.ChatModelConfig{
			Model: provider.Model,
			// The shared proxy-aware client; Ollama usually runs locally,
			// where the proxy is bypassed automatically.
			HTTPClient: netx.Client(0),
		}
		if provider.BaseURL != "" {
			cfg.BaseURL = provider.BaseURL
		}
		chatModel, err = ollama.NewChatModel(ctx, cfg)
		if err != nil {
			return nil, setupError(provider, err)
		}

	case config.ProviderTypeQwen:
		// Alibaba Qwen
		cfg := &qwen.ChatModelConfig{
			APIKey:     provider.APIKey,
			Model:      provider.Model,
			HTTPClient: netx.Client(0),
		}
		if provider.BaseURL != "" {
			cfg.BaseURL = provider.BaseURL
		}
		chatModel, err = qwen.NewChatModel(ctx, cfg)
		if err != nil {
			return nil, setupError(provider, err)
		}

	case config.ProviderTypeDeepSeek:
		// DeepSeek
		cfg := &deepseek.ChatModelConfig{
			APIKey:     provider.APIKey,
			Model:      provider.Model,
			HTTPClient: netx.Client(0),
		}
		if provider.BaseURL != "" {
			cfg.BaseURL = provider.BaseURL
		}
		chatModel, err = deepseek.NewChatModel(ctx, cfg)
		if err != nil {
			return nil, setupError(provider, err)
		}

	case config.APITypeOpenAIResponses:
		// The OpenAI Responses API, which eino-ext does not cover.
		chatModel, err = newResponsesChatModel(provider)
		if err != nil {
			return nil, setupError(provider, err)
		}

	case config.ProviderTypeGemini:
		// Google Gemini - need to create genai client first
		genaiCfg := &genai.ClientConfig{APIKey: provider.APIKey, HTTPClient: netx.Client(0)}
		if provider.BaseURL != "" {
			genaiCfg.HTTPOptions.BaseURL = provider.BaseURL
		}
		genaiClient, err := genai.NewClient(ctx, genaiCfg)
		if err != nil {
			return nil, setupError(provider, err)
		}
		cfg := &gemini.Config{
			Client: genaiClient,
			Model:  provider.Model,
		}
		chatModel, err = gemini.NewChatModel(ctx, cfg)
		if err != nil {
			return nil, setupError(provider, err)
		}

	default:
		return nil, fmt.Errorf("不支持的模型类型：%s", provider.EffectiveAPIType())
	}

	return &Client{
		provider: provider,
		model:    chatModel,
		mws:      mws,
	}, nil
}

// setupError turns an upstream SDK failure into a message that names the
// provider and, for the common case of a missing credential, says so plainly
// instead of quoting the SDK's environment-variable wording.
func setupError(provider config.Provider, err error) error {
	if err == nil {
		return nil
	}
	low := strings.ToLower(err.Error())
	switch {
	case strings.Contains(low, "api key") || strings.Contains(low, "apikey") ||
		strings.Contains(low, "authtoken") || strings.Contains(low, "api_key"):
		return fmt.Errorf("模型「%s」的 API Key 无效或缺失，请在设置 → 模型中检查", provider.Name)
	default:
		return fmt.Errorf("模型「%s」初始化失败：%s", provider.Name, firstLine(err.Error()))
	}
}

// firstLine keeps an error to its first line so a multi-line SDK dump does not
// take over the status bar.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// ChatResponse represents the response from a chat completion
type ChatResponse struct {
	Content   string
	Reasoning string // Model thinking process, if any
	Done      bool

	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	CachedTokens     int
	ReasoningTokens  int
}

// Chat sends a chat completion request with streaming support
func (c *Client) Chat(ctx context.Context, messages []ChatMessage, onChunk func(string), onReasoning ...func(string)) (*ChatResponse, error) {
	mws := c.mws.For(c.provider.Name, c.provider.Model)
	messages, _ = applyRequestMiddleware(ctx, mws, c.provider.Name, c.provider.Model, messages)

	call := func() (*ChatResponse, error) {
		// Convert messages to eino format
		einoMessages := make([]*schema.Message, len(messages))
		for i, msg := range messages {
			einoMessages[i] = toEinoMessage(msg)
		}
		chunk := wrapContentEmitter(ctx, mws, onChunk)
		reasoning := wrapReasoningEmitters(ctx, mws, onReasoning)

		// If streaming callback is provided, use Stream
		if onChunk != nil {
			return c.chatWithStream(ctx, einoMessages, chunk, reasoning)
		}

		// Otherwise use Generate
		return c.chatWithoutStream(ctx, einoMessages)
	}

	resp, err := call()
	if err != nil {
		message, retry := mws.OnError(ctx, err)
		if retry && ctx.Err() == nil {
			resp, err = call()
			if err == nil {
				mws.AfterResponse(ctx, resp)
				return resp, nil
			}
			message, _ = mws.OnError(ctx, err)
		}
		if message != "" {
			return nil, fmt.Errorf("%s", message)
		}
		return nil, err
	}
	mws.AfterResponse(ctx, resp)
	return resp, nil
}

// wrapContentEmitter applies chunk middleware to the content callback.
func wrapContentEmitter(ctx context.Context, mws MiddlewareChain, onChunk func(string)) func(string) {
	if onChunk == nil {
		return nil
	}
	if len(mws) == 0 {
		return onChunk
	}
	index := 0
	return func(text string) {
		index++
		out := mws.OnChunk(ctx, MiddlewareChunk{Channel: "content", Index: index, Text: text})
		if out.Text != "" {
			onChunk(out.Text)
		}
	}
}

// wrapReasoningEmitters applies chunk middleware to reasoning callbacks.
func wrapReasoningEmitters(ctx context.Context, mws MiddlewareChain, callbacks []func(string)) []func(string) {
	if len(callbacks) == 0 {
		return nil
	}
	if len(mws) == 0 {
		return callbacks
	}
	wrapped := make([]func(string), 0, len(callbacks))
	for _, cb := range callbacks {
		if cb == nil {
			continue
		}
		cb := cb
		index := 0
		wrapped = append(wrapped, func(text string) {
			index++
			out := mws.OnChunk(ctx, MiddlewareChunk{Channel: "reasoning", Index: index, Text: text})
			if out.Text != "" {
				cb(out.Text)
			}
		})
	}
	return wrapped
}

// chatWithStream sends a streaming chat completion request
func (c *Client) chatWithStream(ctx context.Context, messages []*schema.Message, onChunk func(string), onReasoning []func(string)) (*ChatResponse, error) {
	// Create stream reader
	streamReader, err := c.model.Stream(ctx, messages)
	if err != nil {
		return nil, fmt.Errorf("failed to create stream: %w", err)
	}

	defer streamReader.Close()

	var fullContent strings.Builder
	var fullReasoning strings.Builder
	var usage *schema.TokenUsage
	var think thinkStream
	emitContent := func(text string) {
		fullContent.WriteString(text)
		onChunk(text)
	}
	emitReasoning := func(text string) {
		fullReasoning.WriteString(text)
		for _, cb := range onReasoning {
			if cb != nil {
				cb(text)
			}
		}
	}

	// Read from stream
	for {
		chunk, err := streamReader.Recv()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("failed to receive from stream: %w", err)
		}

		if chunk == nil {
			continue
		}
		takeUsage(&usage, chunk)
		if chunk.Content != "" {
			think.feed(chunk.Content, emitContent, emitReasoning)
		}
		if chunk.ReasoningContent != "" {
			emitReasoning(stripThinkTags(chunk.ReasoningContent))
		}
	}
	think.flush(emitContent, emitReasoning)

	return newChatResponse(fullContent.String(), fullReasoning.String(), usage), nil
}

// chatWithoutStream sends a non-streaming chat completion request
func (c *Client) chatWithoutStream(ctx context.Context, messages []*schema.Message) (*ChatResponse, error) {
	// Generate response
	response, err := c.model.Generate(ctx, messages)
	if err != nil {
		return nil, fmt.Errorf("failed to generate response: %w", err)
	}

	content := ""
	reasoning := ""
	var usage *schema.TokenUsage
	if response != nil {
		content = response.Content
		reasoning = response.ReasoningContent
		if response.ResponseMeta != nil {
			usage = response.ResponseMeta.Usage
		}
	}

	return newChatResponse(content, reasoning, usage), nil
}

// newChatResponse builds a ChatResponse, copying token usage when present.
func newChatResponse(content, reasoning string, usage *schema.TokenUsage) *ChatResponse {
	content, reasoning = splitThinkContent(content, reasoning)
	resp := &ChatResponse{
		Content:   content,
		Reasoning: reasoning,
		Done:      true,
	}
	if usage != nil {
		resp.PromptTokens = usage.PromptTokens
		resp.CompletionTokens = usage.CompletionTokens
		resp.TotalTokens = usage.TotalTokens
		resp.CachedTokens = usage.PromptTokenDetails.CachedTokens
		resp.ReasoningTokens = usage.CompletionTokensDetails.ReasoningTokens
	}
	return resp
}

// ChatNonBlocking sends a chat completion request without streaming
func (c *Client) ChatNonBlocking(ctx context.Context, messages []ChatMessage) (*ChatResponse, error) {
	return c.Chat(ctx, messages, nil)
}
