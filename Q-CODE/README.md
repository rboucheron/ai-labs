# Q-CODE

Q-CODE is a lightweight Go CLI for working with local language models through [Ollama](https://ollama.com). It provides a conversational coding and QA assistant with workspace-aware tools and explicit approval for file writes and shell commands.

The implementation uses only the Go standard library.

## Requirements

- Go 1.23 or later
- Ollama installed and running
- Ollama installed and running; Q-CODE can download a selected model for you

## Install a model

```sh
ollama pull qwen3.5:4b
ollama serve
```

If Ollama is already running as a background service, do not start a second server.

## Build

From this directory:

```sh
go test ./...
go vet ./...
go build -ldflags="-s -w" -o qcode ./cmd/qcode
```

## Usage

```sh
./qcode help
./qcode chat
./qcode chat --model qwen3.5:4b --workspace .
./qcode models
./qcode config
./qcode version
```

Starting Q-CODE does not automatically start, stop, or purge Ollama. This is intentional: an Ollama daemon may be shared by other applications, and Q-CODE must not terminate a process it does not own.

## Configuration

| Variable | Description | Default |
| --- | --- | --- |
| `QCODE_MODEL` | Default model override | Saved model or `qwen3.5:4b` |
| `OLLAMA_HOST` | Ollama API base URL | `http://127.0.0.1:11434` |

## Workspace tools

The model can request the following tools:

- `list_files`: list files in the selected workspace.
- `read_file`: read a workspace file.
- `write_file`: create or replace a workspace file after confirmation.
- `run_cmd`: execute a command in the workspace after confirmation.

The file tools reject paths outside the workspace, including paths that escape through existing symbolic links. Command execution uses the system shell, so review every command carefully before approving it.

## Skills

Load a QA workflow explicitly with `--skill`. The selected prompt is embedded into the binary:

- `playwright.md`
- `maestro.md`
- `triage.md`

## Session commands

- `/clear`: clear conversation history held in memory.
- `/exit`: exit Q-CODE.

Conversation history is not persisted to disk by Q-CODE. The selected default model is stored in `~/.config/qcode/config.json`.

## Safety and resource behavior

- Q-CODE connects only to the configured Ollama HTTP endpoint.
- It does not download models automatically.
- It does not start or stop the Ollama daemon.
- It does not delete models, caches, logs, or user data.
- File writes and shell commands require interactive approval.
- The model context window is capped at 8,192 tokens by default.

## License

See the repository license, if present.
