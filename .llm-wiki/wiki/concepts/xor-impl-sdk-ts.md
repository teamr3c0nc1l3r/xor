---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 14: TypeScript Agent SDK

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

A TypeScript SDK that allows developers to build XOR-powered agentic AI applications from Node.js. Communicates with a XOR agent process via Capn Proto RPC over subprocess pipe. Mirrors the Go Agent SDK API surface.

## Testable Deliverable

Write a TypeScript program that spawns a XOR agent subprocess, sends a prompt via agent.prompt(), streams the response, and registers a custom TypeScript tool. The SDK handles binary protocol (Capn Proto), process lifecycle, and streaming.

## Dependencies

- Phase 0 (Core types and provider interface — needed for Capn Proto schema compatibility)
- Phase 5 (Capn Proto extension protocol — the .capnp schema defines the wire format)
- Phase 1 (Agent loop — the subprocess runs the full xor agent)

## Key Design Decisions

### Communication Model

The TypeScript SDK spawns XOR as a subprocess, connected via Capn Proto RPC over pipes. This means:

- XOR binary must exist on PATH or be specified in config
- SDK sends initialize request, receives capability advertisement
- All tool calls, prompts, and streaming happen through typed Capn Proto capabilities
- The XOR process is managed: spawn, health-check, graceful shutdown

### SDK Surface (TypeScript)

```typescript
import { Agent } from 'xor-sdk';

// Create agent with config
const agent = new Agent({
  model: 'claude-sonnet-4',
  xorPath: '/usr/local/bin/xor',  // optional, defaults to PATH
  tools: [
    {
      name: 'weather',
      description: 'Get weather for a city',
      parameters: { type: 'object', properties: { city: { type: 'string' } } },
      execute: async (args) => { /* fetch weather */ }
    }
  ]
});

// Send a prompt and stream the response
for await (const event of agent.prompt('What is the weather in London?')) {
  if (event.type === 'text') process.stdout.write(event.text);
  if (event.type === 'tool_use') console.log('Tool:', event.toolName, event.args);
  if (event.type === 'error') console.error('Error:', event.error);
}

// Session persistence
agent.session.save();
agent.session.resume('session-id-123');

// Lifecycle hooks
agent.on('tool_call', (event) => console.log('Tool called:', event));
agent.on('error', (event) => console.error(event));

// Shutdown
await agent.close();
```

### Capn Proto in TypeScript (capnp-ts)

The TypeScript SDK uses the `capnp-ts` npm package to compile and use the same `protocol.capnp` schema file that the Go extension system uses. This ensures:

- Identical wire format between Go and TypeScript
- Schema-defined message types, no manual serialization
- Shared `.capnp` files in a `xor-sdk/schemas/` directory
- Auto-generated TypeScript types from the schema

## Packages

```
xor-sdk/ts/
  package.json              # npm package: @xor/sdk
  tsconfig.json
  src/
    index.ts                # Public API exports
    agent.ts                # Agent class — process lifecycle, prompt, tool registration
    stream.ts               # ResponseStream with async iterator
    session.ts              # Session management
    tool.ts                 # Tool registration and execution
    hook.ts                 # Lifecycle hooks
    transport.ts            # Capn Proto subprocess transport (rpc.NewConn equivalent)
    protocol.ts             # Generated type definitions from protocol.capnp
    errors.ts               # Typed error classes
  schemas/
    protocol.capnp          # Shared Capn Proto schema (same as xor-agent/extension/capnp/)
    go.capnp                # Go-specific capnp bindings (for codegen compatibility)
  test/
    agent.test.ts
    transport.test.ts
  README.md

xor-sdk/schemas/            # Shared schema files (used by both Go SDK and TS SDK)
  protocol.capnp            # Single source of truth for the wire protocol
  go.capnp
```

## Key Types & Interfaces

```typescript
interface AgentConfig {
  model?: string;
  provider?: string;
  xorPath?: string;
  tools?: ToolDefinition[];
  hooks?: HookDefinition[];
  session?: SessionConfig;
}

interface ToolDefinition {
  name: string;
  description: string;
  parameters: Record<string, any>;  // JSON Schema
  execute: (args: Record<string, any>) => Promise<ToolResult>;
}

interface ToolResult {
  content: string | ContentPart[];
  isError?: boolean;
}

type ResponseEvent =
  | { type: 'text'; text: string }
  | { type: 'tool_use'; toolName: string; args: Record<string, any> }
  | { type: 'tool_result'; toolName: string; result: ToolResult }
  | { type: 'thinking'; content: string }
  | { type: 'error'; error: Error }
  | { type: 'done'; usage: Usage };

class Agent {
  constructor(config: AgentConfig);
  prompt(message: string): ResponseStream;
  registerTool(tool: ToolDefinition): void;
  on(event: string, handler: Function): void;
  get session(): SessionManager;
  close(): Promise<void>;
}

class ResponseStream implements AsyncIterable<ResponseEvent> {
  [Symbol.asyncIterator](): AsyncIterator<ResponseEvent>;
  close(): void;
}
```

## Test Plan

- Unit tests with mock XOR subprocess (captures + responds to Capn Proto messages)
- Integration test: spawn real xor binary, send prompt, verify streaming response
- Tool registration test: register TypeScript tool, verify it gets called by LLM
- Session persistence test: create session, close agent, resume, verify context preserved
- Error handling test: invalid tool, process crash, timeout

## References

- [[xor-impl-extensions]] — Capn Proto protocol definition and Go extension SDK
- [[xor-impl-agent-print]] — Agent loop that the SDK wraps
- [[xor-llm-provider-system]] — Provider configuration
- [[xor-tool-system]] — Tool definition format
