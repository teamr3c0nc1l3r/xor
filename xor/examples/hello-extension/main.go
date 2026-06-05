// Hello extension — minimal example of a xor extension using the JSONL SDK.
//
// This extension registers a single "hello" tool that returns a greeting.
// It demonstrates the minimum structure required for any xor extension:
//  1. Import the xor-extension SDK (github.com/earendil-works/xor/xor-extension/sdk)
//  2. Define an Extension with tools
//  3. Call sdk.Serve(ext)
//
// Build:
//
//	cd xor/examples/hello-extension
//	go build -o hello-extension .
//
// Test manually:
//
//	echo '{"id":"init","method":"initialize","params":{"protocolVersion":"xor-1.0"}}' \
//	  | ./hello-extension
//
// Expected output:
//
//	{"id":"init","result":{"capabilities":{"tools":["hello"],"hooks":null},"info":{"name":"hello-extension","description":"A simple hello world extension"}}}
package main

import (
	"context"
	"fmt"

	"github.com/earendil-works/xor/xor-extension/sdk"
)

func main() {
	ext := &sdk.Extension{
		Name:        "hello-extension",
		Description: "A simple hello world extension",
		Tools: []sdk.Tool{
			{
				Name:        "hello",
				Description: "Returns a friendly greeting from the extension",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"name": map[string]any{
							"type":        "string",
							"description": "Who to greet (optional)",
						},
					},
				},
				Execute: func(ctx context.Context, args map[string]any) (*sdk.ToolResult, error) {
					greeting := "Hello from extension!"
					if name, ok := args["name"].(string); ok && name != "" {
						greeting = fmt.Sprintf("Hello, %s, from extension!", name)
					}
					return &sdk.ToolResult{
						Content: greeting,
					}, nil
				},
			},
		},
		OnInitialize: func(ctx context.Context) error {
			return nil
		},
		OnShutdown: func(ctx context.Context) error {
			return nil
		},
	}

	sdk.Serve(ext)
}
