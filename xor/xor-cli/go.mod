module github.com/earendil-works/xor/xor-cli

go 1.23

require (
	github.com/earendil-works/xor/xor-agent v0.0.0
	github.com/earendil-works/xor/xor-llm v0.0.0
)

replace (
	github.com/earendil-works/xor/xor-agent => ../xor-agent
	github.com/earendil-works/xor/xor-llm => ../xor-llm
)
