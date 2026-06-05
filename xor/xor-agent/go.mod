module github.com/earendil-works/xor/xor-agent

go 1.23

require (
	github.com/earendil-works/xor/xor-llm v0.0.0
	github.com/fsnotify/fsnotify v1.8.0
)

require gopkg.in/yaml.v3 v3.0.1 // indirect

replace github.com/earendil-works/xor/xor-llm => ../xor-llm
