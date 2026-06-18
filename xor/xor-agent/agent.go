package xoragent

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	xorllm "github.com/earendil-works/xor/xor-llm"
	agentcontext "github.com/earendil-works/xor/xor-agent/context"
	"github.com/earendil-works/xor/xor-agent/prompts"
	"github.com/earendil-works/xor/xor-agent/skills"
	"github.com/earendil-works/xor/xor-agent/tools"
)

// maxToolIterations limits the number of tool-use → execute rounds to prevent
// infinite loops when the LLM keeps requesting tools without producing a final response.
const maxToolIterations = 25

// Agent is the core agent loop. It manages conversation state, calls the LLM,
// executes tools, and loops until a final response is produced.
//
// Phase 1: Prompt() is NOT safe for concurrent use. The mutex protects
// State() and Messages() accessors for single-goroutine observation.
// Full thread-safety is a Phase 2 goal.
type Agent struct {
	provider xorllm.Provider
	model    string
	cfg      AgentConfig

	messages []xorllm.Message
	state    AgentState
	registry *tools.ToolRegistry

	// Discovered resource caches (populated lazily on first
	// buildSystemPrompt call; read-only after that).
	skillList   []skills.Skill
	contextList []agentcontext.ContextFile
	promptList  []prompts.PromptTemplate

	mu sync.Mutex
}

// NewAgent creates a new agent with the given configuration.
func NewAgent(config AgentConfig) *Agent {
	registry := tools.NewToolRegistry()
	for _, td := range config.Tools {
		registry.Register(td)
	}

	return &Agent{
		provider: config.Provider,
		model:    config.Model,
		cfg:      config,
		registry: registry,
		state:    StateIdle,
	}
}

// ---------------------------------------------------------------------------
// Public accessors (safe for concurrent read)
// ---------------------------------------------------------------------------

// State returns the current agent state.
func (a *Agent) State() AgentState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

// Model returns the current model identifier.
func (a *Agent) Model() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.model
}

// SetModel changes the active model. Safe for concurrent use.
func (a *Agent) SetModel(model string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.model = model
}

// SetThinking changes the thinking level for subsequent requests.
// Safe for concurrent use.
func (a *Agent) SetThinking(level xorllm.ThinkingLevel) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Thinking = level
}

// ExecuteToolCall executes a single tool call and returns the resulting
// tool message. This is a public wrapper around the unexported
// executeOneTool so streaming bridges (which receive tool calls from
// delta events) can execute them and feed the result back to the
// next LLM call.
//
// Returns nil if the tool is not found in the registry.
func (a *Agent) ExecuteToolCall(ctx context.Context, tc xorllm.ToolCall) *xorllm.Message {
	return a.executeOneTool(ctx, tc)
}

// Messages returns a copy of the conversation history.
func (a *Agent) Messages() []xorllm.Message {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := make([]xorllm.Message, len(a.messages))
	copy(result, a.messages)
	return result
}

// LoadedSkills returns a copy of the discovered skills. The list is
// populated lazily on the first Prompt call (or buildSystemPrompt call).
// Returns an empty slice if no Skills loader is configured or if
// discovery has not yet run.
func (a *Agent) LoadedSkills() []skills.Skill {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := make([]skills.Skill, len(a.skillList))
	copy(result, a.skillList)
	return result
}

// LoadedContextFiles returns a copy of the discovered context files.
// The list is populated lazily on the first Prompt call.
func (a *Agent) LoadedContextFiles() []agentcontext.ContextFile {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := make([]agentcontext.ContextFile, len(a.contextList))
	copy(result, a.contextList)
	return result
}

// LoadedPromptTemplates returns a copy of the discovered prompt
// templates. The list is populated lazily on the first Prompt call.
func (a *Agent) LoadedPromptTemplates() []prompts.PromptTemplate {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := make([]prompts.PromptTemplate, len(a.promptList))
	copy(result, a.promptList)
	return result
}

// RefreshDiscoveries runs the configured loaders and caches the
// results. Safe to call before any Prompt call (used by the TUI to
// populate the welcome screen with the discovered lists at startup).
// Idempotent. Discovery errors are ignored — they will be re-attempted
// on the next buildSystemPrompt call.
func (a *Agent) RefreshDiscoveries() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.Skills != nil {
		if skills, err := a.cfg.Skills.DiscoverSkills(); err == nil {
			a.skillList = skills
		}
	}
	if a.cfg.Context != nil {
		if files, err := a.cfg.Context.Discover(a.cwdForDiscovery()); err == nil {
			a.contextList = files
		}
	}
	if a.cfg.Prompts != nil {
		if templates, err := a.cfg.Prompts.DiscoverTemplates(); err == nil {
			a.promptList = templates
		}
	}
}

// Reset clears the conversation history and resets state.
func (a *Agent) Reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.messages = nil
	a.state = StateIdle
}

// SetOnEvent sets the event callback on an already-constructed agent.
// This is used by CLI modes (json, rpc) that need to attach an event
// handler without recreating the agent. It is safe to call before Prompt.
func (a *Agent) SetOnEvent(fn func(ctx context.Context, event AgentEvent) error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.OnEvent = fn
}

// AppendMessages appends one or more messages to the agent's conversation
// history. Used by the TUI bridge to synchronize streaming results back
// into the agent state after a PromptStream call completes.
func (a *Agent) AppendMessages(msgs ...xorllm.Message) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.messages = append(a.messages, msgs...)
}

// ---------------------------------------------------------------------------
// Prompt (main entry point)
// ---------------------------------------------------------------------------

// Prompt sends a user message to the agent, runs the agent loop, and returns
// the final response. The agent may make multiple LLM calls, executing tools
// between them, until a final text response is produced.
//
// Prompt is NOT safe for concurrent use. Call from a single goroutine.
func (a *Agent) Prompt(ctx context.Context, msg string) (*xorllm.Response, error) {
	// Build the message list starting from the existing conversation history.
	a.mu.Lock()
	a.messages = a.buildMessages(msg, a.messages)
	a.state = StateThinking
	a.mu.Unlock()

	if a.cfg.Verbose {
		fmt.Printf("[xor] user: %s\n", msg)
	}

	var lastResponse *xorllm.Response

	for i := 0; i < maxToolIterations; i++ {
		if a.cfg.Verbose {
			fmt.Printf("[xor] LLM call %d (%d messages)...\n", i+1, len(a.messages))
		}

		// Build the LLM request.
		req := &xorllm.Request{
			Model:    a.model,
			Messages: a.messages,
			System:   a.buildSystemPrompt(),
			MaxTokens: a.cfg.MaxTokens,
		}
		if tc := a.thinkingConfig(); tc != nil {
			req.Thinking = tc
		}

		// Inject tools if any are registered.
		toolList := a.registry.ToLLMTools()
		if len(toolList) > 0 {
			req.Tools = toolList
		}

		// Call the provider.
		resp, err := a.provider.Complete(ctx, req)
		if err != nil {
			a.mu.Lock()
			a.state = StateError
			a.mu.Unlock()
			a.emitEvent(ctx, AgentEvent{
				Type:    AgentError,
				Content: err.Error(),
			})
			return nil, fmt.Errorf("agent: provider call %d: %w", i+1, err)
		}

		if a.cfg.Verbose {
			fmt.Printf("[xor] stop reason: %s\n", resp.StopReason)
		}

		// Emit events for each content block in the response.
		for _, block := range resp.Content {
			switch block.Type {
			case xorllm.ContentText:
				if err := a.emitEvent(ctx, AgentEvent{Type: AgentText, Content: block.Text}); err != nil {
					return nil, err
				}
			case xorllm.ContentToolUse:
				inputStr := string(block.Input)
				if err := a.emitEvent(ctx, AgentEvent{
					Type: AgentToolUse,
					Data: map[string]any{
						"name":  block.ToolName,
						"input": inputStr,
						"id":    block.ToolUseID,
					},
				}); err != nil {
					return nil, err
				}
			case xorllm.ContentThinking:
				if err := a.emitEvent(ctx, AgentEvent{Type: AgentThinking, Content: block.Thinking}); err != nil {
					return nil, err
				}
			}
		}

		// Append the assistant response to messages.
		a.mu.Lock()
		a.messages = append(a.messages, xorllm.Message{
			Role:    xorllm.RoleAssistant,
			Content: resp.Content,
		})
		a.mu.Unlock()

		// Check if the response contains tool calls.
		toolCalls := resp.ToolCalls()
		if len(toolCalls) == 0 {
			// No tool calls — this is the final response.
			lastResponse = resp
			a.mu.Lock()
			a.state = StateIdle
			a.mu.Unlock()

			// Emit usage and done events.
			a.emitEvent(ctx, AgentEvent{
				Type: AgentUsage,
				Data: map[string]any{
					"input_tokens":    resp.Usage.InputTokens,
					"output_tokens":   resp.Usage.OutputTokens,
					"thinking_tokens": resp.Usage.ThinkingTokens,
				},
			})
			a.emitEvent(ctx, AgentEvent{
				Type: AgentDone,
				Data: map[string]any{
					"stop_reason": resp.StopReason,
				},
			})

			return resp, nil
		}

		if a.cfg.Verbose {
			fmt.Printf("[xor] executing %d tool call(s)...\n", len(toolCalls))
		}

		// Execute each tool call and append results.
		a.mu.Lock()
		a.state = StateExecuting
		a.mu.Unlock()

		for _, tc := range toolCalls {
			resultMsg := a.executeOneTool(ctx, tc)
			if resultMsg != nil {
				a.mu.Lock()
				a.messages = append(a.messages, *resultMsg)
				a.mu.Unlock()

				// Extract the result text for the event.
				resultText := ""
				for _, cb := range resultMsg.Content {
					resultText = cb.ToolResultText()
					if resultText != "" {
						break
					}
				}
				a.emitEvent(ctx, AgentEvent{
					Type:    AgentToolResult,
					Content: resultText,
					Data: map[string]any{
						"id":       tc.ID,
						"is_error": false,
					},
				})
			}
		}

		a.mu.Lock()
		a.state = StateThinking
		a.mu.Unlock()
		lastResponse = resp
	}

	// Max iterations reached without a final text response.
	return lastResponse, fmt.Errorf(
		"agent: max tool iterations (%d) reached without final response",
		maxToolIterations,
	)
}

// PromptStream sends a user message and returns a channel of stream events.
// The caller must drain the channel. Streaming does not support tool execution
// in Phase 1 — tools are handled in non-streaming mode only.
//
// Phase 1: basic streaming of text responses. Tool execution during streaming
// is not yet supported.
func (a *Agent) PromptStream(ctx context.Context, msg string) (<-chan xorllm.StreamEvent, error) {
	a.mu.Lock()
	a.messages = a.buildMessages(msg, a.messages)
	a.state = StateThinking
	a.mu.Unlock()

	req := a.buildStreamRequest()
	ch, err := a.provider.CompleteStream(ctx, req)
	if err != nil {
		a.mu.Lock()
		a.state = StateError
		a.mu.Unlock()
		return nil, fmt.Errorf("agent: stream call: %w", err)
	}

	return ch, nil
}

// PromptStreamContinue sends another streaming request using the
// agent's current message history WITHOUT appending a new user
// message. Used by streaming bridges that have just appended a tool
// result and want the LLM to continue (after tool execution during
// streaming). The LLM APIs require every assistant tool_call block
// to be followed by a tool result; a fresh user message in between
// would break that contract.
func (a *Agent) PromptStreamContinue(ctx context.Context) (<-chan xorllm.StreamEvent, error) {
	a.mu.Lock()
	a.state = StateThinking
	a.mu.Unlock()

	req := a.buildStreamRequest()
	ch, err := a.provider.CompleteStream(ctx, req)
	if err != nil {
		a.mu.Lock()
		a.state = StateError
		a.mu.Unlock()
		return nil, fmt.Errorf("agent: stream continue: %w", err)
	}

	return ch, nil
}

// buildStreamRequest builds a streaming LLM request from the current
// agent state. Used by both PromptStream and PromptStreamContinue.
func (a *Agent) buildStreamRequest() *xorllm.Request {
	a.mu.Lock()
	messages := make([]xorllm.Message, len(a.messages))
	copy(messages, a.messages)
	a.mu.Unlock()

	req := &xorllm.Request{
		Model:     a.model,
		Messages:  messages,
		System:    a.buildSystemPrompt(),
		MaxTokens: a.cfg.MaxTokens,
		Stream:    true,
	}
	if tc := a.thinkingConfig(); tc != nil {
		req.Thinking = tc
	}

	toolList := a.registry.ToLLMTools()
	if len(toolList) > 0 {
		req.Tools = toolList
	}

	return req
}

// ---------------------------------------------------------------------------
// Event emission
// ---------------------------------------------------------------------------

// emitEvent calls the OnEvent callback if configured.
// Returns the error from the callback, or nil if no callback is set.
func (a *Agent) emitEvent(ctx context.Context, event AgentEvent) error {
	if a.cfg.OnEvent == nil {
		return nil
	}
	return a.cfg.OnEvent(ctx, event)
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// buildMessages creates the message list for an LLM request.
// It appends the user's new message to the existing conversation history.
func (a *Agent) buildMessages(msg string, history []xorllm.Message) []xorllm.Message {
	result := make([]xorllm.Message, len(history))
	copy(result, history)
	result = append(result, xorllm.NewTextMessage(xorllm.RoleUser, msg))
	return result
}

// defaultSystemPrompt returns the default system prompt for the agent.
func (a *Agent) defaultSystemPrompt() string {
	if a.cfg.SystemPrompt != "" {
		return a.cfg.SystemPrompt
	}
	return "You are xor, an AI coding assistant built for efficiency. " +
		"You help users by writing code, reading files, and executing commands. " +
		"Be concise and precise. Use the tools available to you to accomplish tasks."
}

// buildSystemPrompt returns the full system prompt including loader-injected
// content (context files, skill descriptions) and tool descriptions.
//
// The function takes the agent's lock so that the discovered-list caches
// can be updated safely. It is safe to call from any goroutine; the
// existing call sites in Prompt and PromptStream invoke it without
// holding the lock themselves.
func (a *Agent) buildSystemPrompt() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	prompt := a.defaultSystemPrompt()

	// 1. Context files (AGENTS.md, CLAUDE.md, etc.) — info block.
	if a.cfg.Context != nil {
		if files, err := a.cfg.Context.Discover(a.cwdForDiscovery()); err == nil {
			a.contextList = files
			if info := agentcontext.InfoContent(files); info != "" {
				prompt += "\n\n" + info
			}
		} else if a.cfg.Verbose {
			fmt.Printf("[xor] context discovery error: %v\n", err)
		}
	}

	// 2. Skill descriptions (appended after the system prompt + context).
	if a.cfg.Skills != nil {
		if skills, err := a.cfg.Skills.DiscoverSkills(); err == nil {
			a.skillList = skills
			prompt = a.cfg.Skills.InjectDescriptions(skills, prompt)
		} else if a.cfg.Verbose {
			fmt.Printf("[xor] skill discovery error: %v\n", err)
		}
	}

	// 3. Prompt templates — discovered for accessors/slash commands;
	//    not auto-injected into the system prompt.
	if a.cfg.Prompts != nil {
		if templates, err := a.cfg.Prompts.DiscoverTemplates(); err == nil {
			a.promptList = templates
		} else if a.cfg.Verbose {
			fmt.Printf("[xor] prompt discovery error: %v\n", err)
		}
	}

	// 4. Tool list.
	if a.registry != nil && a.registry.Size() > 0 {
		prompt += "\n\nYou have access to the following tools:\n"
		for _, td := range a.registry.List() {
			prompt += fmt.Sprintf("- %s: %s\n", td.Name, td.Description)
		}
	}

	return prompt
}

// thinkingConfig returns the ThinkingConfig for the current agent
// configuration, or nil if thinking is disabled (empty or
// ThinkingNone). Provider code uses this to decide whether to
// request extended reasoning.
func (a *Agent) thinkingConfig() *xorllm.ThinkingConfig {
	if a.cfg.Thinking == "" || a.cfg.Thinking == xorllm.ThinkingNone {
		return nil
	}
	return xorllm.NewThinkingConfig(a.cfg.Thinking)
}

// cwdForDiscovery returns the working directory for context-file
// discovery. Defaults to "." when unset; a follow-up plan can thread
// an explicit cwd through AgentConfig.
func (a *Agent) cwdForDiscovery() string {
	return "."
}

// executeOneTool executes a single tool call and returns the tool result message.
// Returns nil if the tool definition is not found.
func (a *Agent) executeOneTool(ctx context.Context, tc xorllm.ToolCall) *xorllm.Message {
	// Look up the tool definition.
	td, ok := a.registry.Get(tc.Name)
	if !ok {
		if a.cfg.Verbose {
			fmt.Printf("[xor] unknown tool: %s\n", tc.Name)
		}
		content, _ := json.Marshal(fmt.Sprintf("Unknown tool: %q. Available tools: %v",
			tc.Name, a.registry.Names()))
		msg := xorllm.NewToolResultMessage(tc.ID, content, true)
		return &msg
	}

	// Parse arguments.
	var args map[string]any
	if len(tc.Arguments) > 0 {
		raw := tc.Arguments
		// Handle double-encoded arguments: if raw is a JSON string, unwrap it.
		var s string
		if json.Unmarshal(raw, &s) == nil {
			raw = json.RawMessage(s)
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			msg := xorllm.NewToolResultMessage(tc.ID,
				mustJSON(fmt.Sprintf("Error parsing arguments: %v", err)), true)
			return &msg
		}
	}
	if args == nil {
		args = make(map[string]any)
	}

	if a.cfg.Verbose {
		argsJSON, _ := json.MarshalIndent(args, "", "  ")
		fmt.Printf("[xor] calling %s with %s\n", tc.Name, string(argsJSON))
	}

	// Wrap the context with the tool's update callback if set,
	// so tools that support streaming (e.g., bash) can emit
	// progress updates through it.
	toolCtx := ctx
	if td.OnUpdate != nil {
		toolCtx = tools.WithUpdateCallback(ctx, td.OnUpdate)
	}

	// Execute the tool.
	result, err := td.Execute(toolCtx, args)
	if err != nil {
		msg := xorllm.NewToolResultMessage(tc.ID,
			mustJSON(fmt.Sprintf("Tool execution error: %v", err)), true)
		return &msg
	}

	// Build the tool result content (always a JSON-encoded string).
	contentStr := result.Content
	if result.IsError {
		contentStr = "Error: " + contentStr
	}

	// Apply truncation. If the tool already truncated (e.g., ReadTool
	// truncates inline), Truncate is idempotent — the notice is already appended.
	truncated, _ := tools.Truncate(contentStr)

	msg := xorllm.NewToolResultMessage(tc.ID, mustJSON(truncated), result.IsError)
	return &msg
}

// mustJSON marshals a string into a JSON raw message.
// Since strings always marshal successfully, errors are treated as bugs.
func mustJSON(s string) json.RawMessage {
	data, err := json.Marshal(s)
	if err != nil {
		// json.Marshal of a string always succeeds.
		panic(fmt.Sprintf("json.Marshal string: %v", err))
	}
	return data
}
