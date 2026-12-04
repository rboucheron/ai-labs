# Ollama Go client

This directory is an independent Go module for using the Ollama HTTP API:

```text
github.com/rboucheron/ai-labs/client/ollama
```

The module uses only the Go standard library. In this repository, the root
`go.work` file makes it available to `ia-cli` without a published release.
Add another repository module to the workspace with `go work use ./path/to/module`.
To use the client from outside this repository, require a published version;
Go versions for this nested module should use tags such as
`client/ollama/v1.0.0`.

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/rboucheron/ai-labs/client/ollama"
)

func main() {
	client := ollama.New("http://127.0.0.1:11434")
	models, err := client.ListModels(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(models)
}
```

Use `CreateModel` to derive a local profile with model parameters, and
`PullModel` to download a registry model while receiving streaming progress:

```go
err := client.CreateModel(
	context.Background(),
	"qwen3.5:9b-32k",
	"qwen3.5:9b",
	map[string]any{"num_ctx": 32768},
	nil,
)
if err != nil {
	log.Fatal(err)
}
```

Run its tests from this directory with `go test ./...`.
