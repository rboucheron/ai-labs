# Q-CODE

Q-CODE is a lightweight Go CLI for working with local language models through [Ollama](https://ollama.com). It provides a conversational coding and QA assistant with workspace-aware tools and explicit approval for file writes and shell commands.

The implementation uses only the Go standard library.

## Requirements

- Go 1.23 or later
- Ollama installed and running

## Choose a 4B model

Start Ollama, then launch the interactive model selector:

```sh
ollama serve
./qcode models
```

Q-CODE displays the curated official Ollama Library catalogue, marks models already installed, downloads your selection with progress feedback, and saves it as the default. Use `./qcode models --list` to print the catalogue without selecting a model. Listing works even when Ollama is offline; installed status is then unavailable.

### Chat models

| Model | Focus | Tool calling |
| --- | --- | --- |
| `qwen3.5:4b` | Multilingual reasoning, coding, and image input | Yes |
| `qwen3:4b` | Reasoning, coding, and multilingual chat | Yes |
| `qwen3-vl:4b` | Vision-language and agent workflows | Yes |
| `nemotron-3-nano:4b` | Agentic reasoning; 3.5B active parameters in a 30B MoE model | Yes |
| `bonsai-2:4b` | Efficient ternary-weight multimodal model | Yes |
| `gemma3:4b` | General chat and image understanding | No |
| `medgemma1.5:4b` | Medical text and image understanding | No |
| `translategemma:4b` | Translation across 55 languages | No |
| `qwen:4b` | Legacy Qwen 1.5 model | No |

### Specialized 4B models

The following official Ollama models are also listed for reference, but cannot be selected as Q-CODE chat models because they return decisions or scores instead of conversational answers:

- `d3:4b`
- `tev1:4b`
- `pplx-decider-flash:4b`

The catalogue is a curated snapshot of official Ollama Library entries with an exact `:4b` tag. It does not attempt to index every third-party community fine-tune. Gemma E4B is not included because its Ollama tag is `:e4b`, not `:4b`.

Models without advertised tool calling can still chat, but Q-CODE disables workspace tools for those sessions. You can also use any other model already installed in Ollama with `./qcode chat --model MODEL_NAME`.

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
./qcode models
./qcode models --list
./qcode chat
./qcode chat --model qwen3.5:4b --workspace .
./qcode chat --skill playwright
./qcode config
./qcode version
```

Starting Q-CODE does not automatically start, stop, or purge Ollama. This is intentional: an Ollama daemon may be shared by other applications, and Q-CODE must not terminate a process it does not own. Cleanup is available only through the explicit `qcode purge` command.

## Configuration

| Variable | Description | Default |
| --- | --- | --- |
| `QCODE_MODEL` | Default model override | Saved model or `qwen3.5:4b` |
| `OLLAMA_HOST` | Ollama API base URL | `http://127.0.0.1:11434` |

The selected default model is stored in `~/.config/qcode/config.json`. The `QCODE_MODEL` environment variable takes precedence over the saved value.

## Terminal experience

Q-CODE uses a small, dependency-free terminal UI package for its visual identity:

- A compact ASCII wordmark with a cyan / violet accent palette.
- Colored status messages, model selection, tool activity, and download progress.
- A lightweight thinking spinner while Ollama responds.
- Plain-text fallback when output is redirected, the terminal is dumb, or `NO_COLOR` is set.

The UI is built on the Go standard library and does not require a terminal styling framework.

## Workspace tools

Models with tool-calling support can request:

- `list_files`: list files in the selected workspace.
- `read_file`: read a workspace file.
- `write_file`: create or replace a workspace file after confirmation.
- `run_cmd`: execute a command in the workspace after confirmation.

The file tools reject paths outside the workspace, including paths that escape through existing symbolic links. Command execution uses the system shell, so review every command carefully before approving it.

## Skills

Load a QA workflow explicitly with `--skill`. The selected prompt is embedded into the binary:

- `./qcode chat --skill playwright`
- `./qcode chat --skill maestro`
- `./qcode chat --skill triage`

## Session commands

- `/clear`: clear conversation history held in memory.
- `/exit`: exit Q-CODE.

Conversation history is not persisted to disk by Q-CODE.

## Safety and resource behavior

- Q-CODE connects only to the configured Ollama HTTP endpoint.
- Models are downloaded only after the user selects one and confirms the download.
- It does not start or stop the Ollama daemon.
- The Q-CODE CLI does not automatically delete models or user data. The explicit `qcode purge` command can remove Ollama models and Q-CODE-specific configuration/cache directories after confirmation.
- File writes and shell commands require interactive approval.
- The model context window is capped at 8,192 tokens by default.
- Chat requests use a one-minute Ollama keep-alive, so an idle model is unloaded automatically instead of occupying memory indefinitely.
- On macOS, Q-CODE checks `memory_pressure -Q` before launching a model. It requires at least 40% system-wide free memory for models up to 4 GiB, then adds 5 percentage points for each additional 4 GiB of model weights (capped at 95%). If the reading is below the model-specific threshold, Q-CODE refuses to start the chat.

## macOS memory guard

Before starting a chat, Q-CODE reads the system-wide free-memory percentage from macOS `memory_pressure -Q`. Models up to 4 GiB require at least 40% free memory. For each additional 4 GiB of model size, the required margin increases by 5 percentage points, up to 95%. If the check cannot be run or parsed, Q-CODE fails closed rather than launching a model without a reliable reading. This check is macOS-only; other operating systems are unaffected.

## Cleanup

Cleanup is built into the Go CLI:

```sh
./qcode purge --runtime --dry-run
./qcode purge --runtime
./qcode purge --dry-run
./qcode purge
```

By default, `purge` unloads models currently loaded in Ollama to release their runtime memory (including the in-memory KV cache), removes every model from the configured Ollama instance, and removes Q-CODE configuration and Q-CODE-specific cache directories. Use `--runtime` to only unload models and release runtime memory, `--models` to remove model files, `--config` or `--cache` to select Q-CODE data, and `--dry-run` to preview. Runtime unloading does not delete model files; chat requests also use a one-minute keep-alive so idle models are unloaded automatically. Removing models affects every application that shares the Ollama instance. Destructive operations require an interactive terminal and the exact confirmation `PURGE`. The command never stops Ollama, deletes Ollama shared cache files or logs, or touches other applications' data or project workspaces. Ollama may recreate runtime memory the next time a model is used.

## License

See the repository license, if present.
