package llm

import (
	"chatgo/internal/config"
	"context"
	"fmt"
	"io"
	"log"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
)

// ReactClient wraps a React Agent for tool-enabled conversations
type ReactClient struct {
	agent   *react.Agent
	model   model.ToolCallingChatModel
	tools   *compose.ToolsNodeConfig
	config  *ReactAgentConfig
	maxStep int
	// mws rewrites request messages, streamed deltas and the final response.
	mws MiddlewareChain
	// provider and model identify this client to middleware matching.
	provider  string
	modelName string
}

// ReactAgentConfig holds configuration for the React Agent
type ReactAgentConfig struct {
	MaxStep            int
	MessageModifier    func(ctx context.Context, input []*schema.Message) []*schema.Message
	ToolReturnDirectly map[string]struct{}
	SystemPrompt       string
	Timeout            time.Duration
}

// ToolCallInfo contains information about a tool call
type ToolCallInfo struct {
	ID        string // Unique identifier for this tool call
	Name      string
	Arguments string
	Result    string
	Error     error
	Duration  time.Duration
	// Images counts image parts returned by an enhanced (multimodal) tool.
	Images int
}

// ToolCallCallback is called when a tool is invoked
type ToolCallCallback func(info ToolCallInfo)

// chunkForwarder lets the stream tool-call checker push model chunks to the UI
// as it reads, so a reply keeps streaming even though the checker consumes the
// whole stream to decide whether the model is calling tools.
type chunkForwarder struct {
	onChunk     func(string)
	onReasoning func(string)
	think       thinkStream
}

func (f *chunkForwarder) content(text string) {
	f.think.feed(text, f.emitContent, f.emitReasoning)
}

func (f *chunkForwarder) reasoning(text string) {
	f.emitReasoning(stripThinkTags(text))
}

func (f *chunkForwarder) flush() {
	f.think.flush(f.emitContent, f.emitReasoning)
}

func (f *chunkForwarder) emitContent(text string) {
	if f.onChunk != nil {
		f.onChunk(text)
	}
}

func (f *chunkForwarder) emitReasoning(text string) {
	if f.onReasoning != nil {
		f.onReasoning(text)
	}
}

type chunkForwarderKey struct{}

func withChunkForwarder(ctx context.Context, f *chunkForwarder) context.Context {
	return context.WithValue(ctx, chunkForwarderKey{}, f)
}

func chunkForwarderFrom(ctx context.Context) *chunkForwarder {
	f, _ := ctx.Value(chunkForwarderKey{}).(*chunkForwarder)
	return f
}

// streamToolCallChecker reports whether a streamed model message contains tool
// calls. It reads the whole stream because models that narrate before calling a
// tool (reasoning, then text, then tool calls) only reveal the call later; the
// chunks it reads are forwarded to the UI so the answer still streams.
func streamToolCallChecker(ctx context.Context, sr *schema.StreamReader[*schema.Message]) (bool, error) {
	defer sr.Close()
	fwd := chunkForwarderFrom(ctx)
	if fwd != nil {
		defer fwd.flush()
	}
	for {
		msg, err := sr.Recv()
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if msg == nil {
			continue
		}
		if fwd != nil {
			if msg.ReasoningContent != "" {
				fwd.reasoning(msg.ReasoningContent)
			}
			if msg.Content != "" {
				fwd.content(msg.Content)
			}
		}
		if len(msg.ToolCalls) > 0 {
			return true, nil
		}
	}
}

// toolObserverKey carries the tool-call callback through the run context.
type toolObserverKey struct{}

// WithToolObserver attaches cb to ctx so wrapped tools report their calls.
func WithToolObserver(ctx context.Context, cb ToolCallCallback) context.Context {
	if cb == nil {
		return ctx
	}
	return context.WithValue(ctx, toolObserverKey{}, cb)
}

func toolObserverOf(ctx context.Context) ToolCallCallback {
	cb, _ := ctx.Value(toolObserverKey{}).(ToolCallCallback)
	return cb
}

// observedTool reports every execution of the tool it wraps to the observer in
// the context, which is how the UI learns a tool ran and what it returned.
type observedTool struct {
	inner tool.BaseTool
	info  *schema.ToolInfo
}

// ObserveTool wraps a tool so its calls are reported to WithToolObserver.
// Enhanced (multimodal) tools keep their enhanced interface so image results
// still reach the model.
func ObserveTool(inner tool.BaseTool) tool.BaseTool {
	info, _ := inner.Info(context.Background())
	if et, ok := inner.(tool.EnhancedInvokableTool); ok {
		return &observedEnhancedTool{inner: et, info: info}
	}
	return &observedTool{inner: inner, info: info}
}

// observedEnhancedTool reports an enhanced tool's calls; the observer sees a
// text summary of the multimodal result.
type observedEnhancedTool struct {
	inner tool.EnhancedInvokableTool
	info  *schema.ToolInfo
}

func (t *observedEnhancedTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return t.inner.Info(ctx)
}

func (t *observedEnhancedTool) InvokableRun(ctx context.Context, arg *schema.ToolArgument, opts ...tool.Option) (*schema.ToolResult, error) {
	cb := toolObserverOf(ctx)
	id := compose.GetToolCallID(ctx)
	name := ""
	if t.info != nil {
		name = t.info.Name
	}
	args := ""
	if arg != nil {
		args = arg.Text
	}
	if cb != nil {
		cb(ToolCallInfo{ID: id, Name: name, Arguments: args})
	}
	start := time.Now()
	res, err := t.inner.InvokableRun(ctx, arg, opts...)
	summary, images := summarizeToolResult(res)
	if err == nil {
		if rewrite := toolResultHookOf(ctx); rewrite != nil {
			summary = rewrite(ctx, name, args, summary)
		}
	}
	if cb != nil {
		cb(ToolCallInfo{ID: id, Name: name, Arguments: args, Result: summary, Error: err, Duration: time.Since(start), Images: images})
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

// summarizeToolResult flattens a ToolResult for logs/UI while preserving the
// full parts for the model.
func summarizeToolResult(res *schema.ToolResult) (string, int) {
	if res == nil {
		return "", 0
	}
	var b strings.Builder
	images := 0
	for _, p := range res.Parts {
		switch p.Type {
		case schema.ToolPartTypeText:
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(p.Text)
		case schema.ToolPartTypeImage:
			images++
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString("[图片]")
		}
	}
	return b.String(), images
}

func (t *observedTool) Info(ctx context.Context) (*schema.ToolInfo, error) { return t.inner.Info(ctx) }

func (t *observedTool) InvokableRun(ctx context.Context, args string, opts ...tool.Option) (string, error) {
	cb := toolObserverOf(ctx)
	id := compose.GetToolCallID(ctx)
	name := ""
	if t.info != nil {
		name = t.info.Name
	}
	inv, ok := t.inner.(tool.InvokableTool)
	if !ok {
		return "", fmt.Errorf("tool %s is not invokable", name)
	}
	if cb != nil {
		cb(ToolCallInfo{ID: id, Name: name, Arguments: args})
	}
	start := time.Now()
	out, err := inv.InvokableRun(ctx, args, opts...)
	if err == nil {
		if rewrite := toolResultHookOf(ctx); rewrite != nil {
			out = rewrite(ctx, name, args, out)
		}
	}
	if cb != nil {
		cb(ToolCallInfo{ID: id, Name: name, Arguments: args, Result: out, Error: err, Duration: time.Since(start)})
	}
	if err != nil {
		// Hand the failure to the model as the tool result instead of failing
		// the whole run, so it can retry or adjust.
		if strings.TrimSpace(out) == "" {
			out = "工具执行失败: " + err.Error()
		}
		return out, nil
	}
	return out, nil
}

// ToolDefinition defines a tool for the React Agent
type ToolDefinition struct {
	Name        string
	Description string
	Parameters  map[string]*schema.ParameterInfo
	Handler     func(ctx context.Context, arguments string) (string, error)
	// EnhancedHandler returns multimodal content (such as screenshots). When
	// set, the tool implements eino's EnhancedInvokableTool instead of the
	// plain text-only InvokableTool.
	EnhancedHandler func(ctx context.Context, arguments string) (*schema.ToolResult, error)
}

// NewReactClientWithEinoTools creates a new React Agent client with pre-built Eino tools
func NewReactClientWithEinoTools(provider config.Provider, einoTools []tool.BaseTool, agentConfig *ReactAgentConfig, mws ...Middleware) (*ReactClient, error) {
	ctx := context.Background()

	// First, create the base chat model
	baseClient, err := NewClient(provider)
	if err != nil {
		return nil, fmt.Errorf("failed to create base client: %w", err)
	}

	// Check if the model supports tool calling
	toolableModel, ok := baseClient.model.(model.ToolCallingChatModel)
	if !ok {
		return nil, fmt.Errorf("model %s does not support tool calling", provider.Type)
	}

	rc, err := createReactClientWithTools(ctx, toolableModel, einoTools, agentConfig, mws...)
	return finishReactClient(rc, err, provider)
}

// finishReactClient records the provider identity a middleware matches on.
func finishReactClient(rc *ReactClient, err error, provider config.Provider) (*ReactClient, error) {
	if err != nil || rc == nil {
		return rc, err
	}
	rc.provider = provider.Name
	rc.modelName = provider.Model
	return rc, nil
}

// createReactClientWithTools creates a ReactClient with given Eino tools
func createReactClientWithTools(ctx context.Context, toolableModel model.ToolCallingChatModel, einoTools []tool.BaseTool, agentConfig *ReactAgentConfig, mws ...Middleware) (*ReactClient, error) {
	// Build tools config
	toolsConfig := &compose.ToolsNodeConfig{
		Tools: einoTools,
	}

	// Set default message modifier if system prompt is provided
	if agentConfig != nil && agentConfig.SystemPrompt != "" && agentConfig.MessageModifier == nil {
		agentConfig.MessageModifier = func(ctx context.Context, input []*schema.Message) []*schema.Message {
			res := make([]*schema.Message, 0, len(input)+1)
			res = append(res, schema.SystemMessage(agentConfig.SystemPrompt))
			res = append(res, input...)
			return res
		}
	}

	// Create agent config
	cfg := &react.AgentConfig{
		ToolCallingModel:      toolableModel,
		ToolsConfig:           *toolsConfig,
		StreamToolCallChecker: streamToolCallChecker,
	}

	// Apply optional configurations
	var baseModifier func(ctx context.Context, input []*schema.Message) []*schema.Message
	if agentConfig != nil {
		if agentConfig.MaxStep > 0 {
			cfg.MaxStep = agentConfig.MaxStep
		}
		if agentConfig.MessageModifier != nil {
			baseModifier = agentConfig.MessageModifier
		}
		if agentConfig.ToolReturnDirectly != nil {
			cfg.ToolReturnDirectly = agentConfig.ToolReturnDirectly
		}
	}
	if cfg.MaxStep <= 0 {
		cfg.MaxStep = config.DefaultReactAgentMaxStep
	}
	cfg.MessageModifier = func(ctx context.Context, input []*schema.Message) []*schema.Message {
		msgs := input
		if baseModifier != nil {
			msgs = baseModifier(ctx, msgs)
		}
		return pruneOldToolImages(msgs, maxRetainedToolImages)
	}

	// Create the agent
	agent, err := react.NewAgent(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create react agent: %w", err)
	}

	log.Printf("[React Agent] Created successfully with %d tools", len(einoTools))
	if agentConfig != nil && agentConfig.Timeout > 0 {
		log.Printf("[React Agent] Timeout configured: %v", agentConfig.Timeout)
	}

	return &ReactClient{
		agent:   agent,
		model:   toolableModel,
		tools:   toolsConfig,
		config:  agentConfig,
		maxStep: cfg.MaxStep,
		mws:     mws,
	}, nil
}

// Chat sends a chat completion request with streaming support using React Agent
func (c *ReactClient) Chat(ctx context.Context, messages []ChatMessage, onChunk func(string), onToolCall ToolCallCallback, onReasoning ...func(string)) (*ChatResponse, error) {
	// Apply timeout if configured
	if c.config != nil && c.config.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.config.Timeout)
		defer cancel()
	}

	mws := c.mws.For(c.providerName(), c.providerModel())
	messages, _ = applyRequestMiddleware(ctx, mws, c.providerName(), c.providerModel(), messages)

	call := func() (*ChatResponse, error) {
		// Convert messages to eino format
		einoMessages := make([]*schema.Message, len(messages))
		for i, msg := range messages {
			einoMessages[i] = toEinoMessage(msg)
		}
		chunk := wrapContentEmitter(ctx, mws, onChunk)
		reasoning := wrapReasoningEmitters(ctx, mws, onReasoning)

		// If streaming callback is provided, use Stream
		if onChunk != nil || onToolCall != nil {
			return c.chatWithStream(ctx, einoMessages, chunk, onToolCall, reasoning)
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

// providerName and providerModel expose the identity a middleware matches on.
// A ReactClient is built from a provider, so the model is the toolable model's
// configured name; an empty name simply matches a wildcard middleware.
func (c *ReactClient) providerName() string { return c.provider }

func (c *ReactClient) providerModel() string { return c.modelName }

// chatWithStream sends a streaming chat completion request via React Agent
func (c *ReactClient) chatWithStream(ctx context.Context, messages []*schema.Message, onChunk func(string), onToolCall ToolCallCallback, onReasoning []func(string)) (*ChatResponse, error) {
	ctx = WithToolObserver(ctx, onToolCall)
	var onReasoningFn func(string)
	if len(onReasoning) > 0 {
		onReasoningFn = onReasoning[0]
	}
	ctx = withChunkForwarder(ctx, &chunkForwarder{onChunk: onChunk, onReasoning: onReasoningFn})
	// Create stream reader
	streamReader, err := c.agent.Stream(ctx, messages)
	if err != nil {
		return nil, c.wrapRunError("failed to create stream", err)
	}

	defer streamReader.Close()

	var fullContent strings.Builder
	var fullReasoning strings.Builder
	var usage *schema.TokenUsage

	// The checker forwarded each step's chunks to the UI; here we only collect
	// the final answer, so nothing is shown twice.
	for {
		chunk, err := streamReader.Recv()
		if err != nil {
			if err == io.EOF {
				log.Printf("[React Agent] Stream ended (EOF)")
				break
			}
			return nil, fmt.Errorf("failed to receive from stream: %w", err)
		}

		if chunk == nil {
			continue
		}

		if chunk.ResponseMeta != nil && chunk.ResponseMeta.Usage != nil {
			usage = chunk.ResponseMeta.Usage
		}
		if chunk.Content != "" {
			fullContent.WriteString(chunk.Content)
		}
		if chunk.ReasoningContent != "" {
			fullReasoning.WriteString(chunk.ReasoningContent)
		}
	}

	return newChatResponse(fullContent.String(), fullReasoning.String(), usage), nil
}

// chatWithoutStream sends a non-streaming chat completion request via React Agent
func (c *ReactClient) chatWithoutStream(ctx context.Context, messages []*schema.Message) (*ChatResponse, error) {
	// Generate response
	response, err := c.agent.Generate(ctx, messages)
	if err != nil {
		return nil, c.wrapRunError("failed to generate response", err)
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

// wrapRunError turns Eino's opaque "[GraphRunError] exceeds max steps" into an
// actionable message showing the configured step budget and how to raise it.
func (c *ReactClient) wrapRunError(prefix string, err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "exceeds max steps") {
		steps := c.maxStep
		if steps <= 0 {
			steps = config.DefaultReactAgentMaxStep
		}
		rounds := max(1, (steps-2)/2)
		return fmt.Errorf("已达到单轮最大工具调用步数上限（%d 步，约 %d 轮工具调用），任务提前中止。可在「设置 → 工具 → 执行步数上限」中调高步数，或发送「继续」让 Agent 接着完成", steps, rounds)
	}
	return fmt.Errorf("%s: %w", prefix, err)
}
