# scudo-ai

scudo-ai is a lightweight Go CLI for working with local language models through [Ollama](https://ollama.com). It provides a conversational coding and QA assistant with workspace-aware tools and explicit approval for file writes and shell commands.

The implementation uses only the Go standard library for its CLI and backend. The optional local web interface uses Preact and Vite.

## Requirements

- Go 1.23 or later
- Ollama installed and running
- Node.js and npm (only to build the optional web interface)

## Choose a 4B model

Start Ollama, then launch the interactive model selector:

```sh
ollama serve
./scudo-ai models
```

scudo-ai displays the curated catalogue and every other model already installed in your Ollama instance. Select a model to download it with a Bubble Tea progress screen and save it as the default. The final entry, **＋ Add a model from URL**, accepts a direct HTTP(S) URL to a downloadable `.gguf` file. scudo-ai checks that the URL is reachable, downloads the GGUF to a temporary file, uploads it to Ollama's blob API, then creates the model through `/api/create`. The Bubble Tea screen displays download, upload, and import progress. The temporary file is removed after the import, and scudo-ai verifies that Ollama registered the model before adding it to the installed-model list. Its local name is derived from the GGUF filename (prefixed with `custom-`). Custom models are treated as chat-only until their capabilities are explicitly known. Use `./scudo-ai models --list` to print available models without selecting one. Listing works even when Ollama is offline; installed status is then unavailable.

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

The following official Ollama models are also listed for reference, but cannot be selected as scudo-ai chat models because they return decisions or scores instead of conversational answers:

- `d3:4b`
- `tev1:4b`
- `pplx-decider-flash:4b`

The catalogue is a curated snapshot of official Ollama Library entries with an exact `:4b` tag. It does not attempt to index every third-party community fine-tune. Gemma E4B is not included because its Ollama tag is `:e4b`, not `:4b`.

Models without advertised tool calling can still chat, but scudo-ai disables workspace tools for those sessions. You can also force a strict chat-only session with `./scudo-ai chat --chat-only`, regardless of the selected model. You can use any other model already installed in Ollama with `./scudo-ai chat --model MODEL_NAME`.

## Build

From the repository root, the Invoke tasks can run these commands:

```sh
inv test
inv build
```

`inv build` creates the `scudo-ai/scudo-ai` executable. The equivalent direct Go commands, from this directory, are:

```sh
go test ./...
go vet ./...
go build -ldflags="-s -w" -o scudo-ai ./cmd/scudo-ai
```

## Usage

```sh
./scudo-ai help
./scudo-ai models
./scudo-ai models --list
./scudo-ai chat
./scudo-ai chat --model qwen3.5:4b --workspace .
./scudo-ai chat --chat-only
./scudo-ai chat --orchestrator --workspace .
./scudo-ai chat --skill playwright
./scudo-ai web
./scudo-ai web --addr 127.0.0.1:8080 --workspace .
./scudo-ai config
./scudo-ai version
```

## Local web interface

scudo-ai can expose the same local Ollama agent through a lightweight Preact chat interface. The Go server serves the built frontend and provides the chat API; no Node.js server is needed at runtime.

Build the interface once from the `scudo-ai` directory:

```sh
cd web
npm install
npm run build
cd ..
```

Then start scudo-ai from the `scudo-ai` directory:

```sh
./scudo-ai web
```

Open [http://127.0.0.1:4173](http://127.0.0.1:4173). The default workspace is the current directory. Use `--workspace PATH` to select another workspace, `--model NAME` to override the configured model, `--think` to enable thinking mode, `--addr HOST:PORT` to change the listening address, or `--web-dir PATH` to select another built frontend directory.

The web interface follows the Foliode chat layout: a centered conversation, restrained message styling, suggestion prompts, a compact composer, and clear loading states. It is built with Preact and has no UI framework dependency.

File writes and shell commands pause the assistant and display an approval card in the conversation. The action only runs after you approve it. Rejecting an action returns a cancellation result to the model. The web server accepts loopback requests only, even if a non-loopback listen address is configured. Conversation history stays in memory and is cleared when the server stops or when you start a new conversation.

The browser interface is local-only. It does not expose a public endpoint and does not add authentication because it is restricted to the local machine. Do not change the loopback protection if you do not understand the security implications.

## Configuration

| Variable | Description | Default |
| --- | --- | --- |
| `SCUDO_AI_MODEL` | Default model override | Saved model or `qwen3.5:4b` |
| `OLLAMA_HOST` | Ollama API base URL | `http://127.0.0.1:11434` |
| `SCUDO_AI_WEB_DIR` | Optional path to built web assets | `web/dist` |

The selected default model is stored in `~/.config/scudo-ai/config.json`. The `SCUDO_AI_MODEL` environment variable takes precedence over the saved value. Existing `~/.config/qcode` settings and `QCODE_MODEL`/`QCODE_WEB_DIR` variables remain supported for compatibility.

## Terminal experience

scudo-ai uses Bubble Tea and Lip Gloss for its terminal UI:

- A compact ASCII wordmark with a cyan / violet accent palette.
- Colored status messages, model selection, tool activity, and download progress.
- A lightweight thinking spinner while Ollama responds.
- Plain-text fallback when output is redirected, the terminal is dumb, or `NO_COLOR` is set.

The UI is built on the Go standard library and does not require a terminal styling framework.


## Chat-only mode

Start `./scudo-ai chat --chat-only` to run a conversation without workspace capabilities. This explicit option overrides model tool-calling support: scudo-ai does not register tool definitions with Ollama and does not create a workspace tool executor for the session. File listing, file reading, file writing, and shell-command execution are therefore unavailable; no approval prompt can enable them. The selected workspace path is ignored in this mode. The terminal displays a persistent `CHAT ONLY` warning. This is an application-level capability restriction, not an operating-system sandbox: the local Ollama service and the scudo-ai process still run with the permissions of the user account.

## Orchestrator mode

Initialize the local ticket backlog once, then start the feature planner with a tool-calling model:

```sh
./scudo-ai ticket init
./scudo-ai chat --orchestrator --workspace .
```

The orchestrator uses a dedicated architecture-planning prompt and exposes only `list_project_tree` and `create_execution_plan`. Tree inspection lists paths without reading file contents and skips `.git`, `node_modules`, `target`, `vendor`, and `.ticket-ai`. A successful plan saves its parent ticket and ordered, single-file micro-tasks atomically in `.ticket-ai/tickets.db`; the chat displays the saved ticket and task sequence. The terminal header shows `[MODE: ORCHESTRATOR]`. This mode cannot be combined with `--chat-only` or `--skill`, and curated models without tool-calling support are rejected.

The current checkout's ticket runner does not execute stored micro-tasks sequentially; orchestrator mode creates plans only.

## Agent security policy

Workspace tools apply a deny-by-default policy before asking for approval:

- File listing hides common secret locations and credential files. File reads and writes reject paths such as `.env`, `.env.*`, `.ssh`, `.aws`, `.gnupg`, `.kube`, `.netrc`, `.npmrc`, private-key files (`.pem`, `.key`, `.p12`, `.pfx`), service-account/credentials JSON files and common SSH key names.
- File tools continue to reject absolute paths, parent traversal and symlinks that resolve outside the selected workspace.
- Shell execution no longer invokes `sh -c`. It parses one command into an executable and arguments, then starts that executable directly. Pipes, chaining, redirections, substitutions, shell escapes and newlines are rejected.
- Commands must use an explicit executable allowlist: `pwd`, `ls`, `cat`, `head`, `tail`, `grep`, `rg`, `wc`, `sort`, `uniq`, `diff`, `file`, `which`, `git`, `go`, `npm`, `bun`, `pnpm`, `yarn`, `pytest` and `make`.
- Destructive or privileged commands are blocked, including `rm`, `rmdir`, `sudo`, `su`, `doas`, `dd`, `mkfs`, `diskutil`, `chmod`, `chown`, `curl`, `wget`, `nc`, `ssh`, `scp`, `osascript`, `security` and `launchctl`. Shell interpreters and general-purpose interpreters (`sh`, `bash`, `zsh`, `fish`, `python`, `node`, `ruby`, `perl`) are not executable through the agent.
- Git is restricted to inspection subcommands. Remote operations and repository mutations such as `push`, `reset`, `clean`, `checkout`, `switch`, `restore`, `config`, `remote`, `rebase`, `gc` and branch/tag creation or deletion are blocked. Go is limited to `test`, `vet`, `build`, `list`, `version` and `env` (environment mutation and custom execution hooks are blocked). Package managers are limited to `run`, `test`, `build`, `list`, `ls` and `version`; install, network, publish and arbitrary execution subcommands are rejected. Project scripts and tests can still execute code, so they remain high-risk and require approval.
- Recursive scans of hidden/ignored files are rejected. `find` is not included in the executable allowlist.

Every file write and every permitted command still requires explicit approval. The CLI, TUI and web interface display the operation, exact command or target, workspace, risk level and reason before the user can approve it. A rejected or policy-blocked action is returned to the model as a failure.

**Important limitation:** this is an application-level command policy, not an operating-system sandbox. Approved commands such as `go test`, `npm run` or `make` can execute project-defined code with the permissions of the current macOS user. Review the exact command and only use trusted workspaces. For stronger isolation, run scudo-ai inside a dedicated macOS account or an OS-level sandbox/container with restricted filesystem and network access.

## Workspace tools

Models with tool-calling support can request:

- `list_files`: list files in the selected workspace.
- `read_file`: read a workspace file.
- `write_file`: create or replace a workspace file after confirmation.
- `run_cmd`: execute a command in the workspace after confirmation.

The file tools reject paths outside the workspace, including paths that escape through existing symbolic links. Command execution does not invoke a shell; it accepts one validated executable and its arguments. Review every command carefully before approving it.

## Skills

Load a QA workflow explicitly with `--skill`. The selected prompt is embedded into the binary:

- `./scudo-ai chat --skill playwright`
- `./scudo-ai chat --skill maestro`
- `./scudo-ai chat --skill triage`

## Session commands

- `/clear`: clear conversation history held in memory.
- `/exit`: exit scudo-ai.

Conversation history is not persisted to disk by scudo-ai.

## Safety and resource behavior

- scudo-ai connects only to the configured Ollama HTTP endpoint.
- Models are downloaded only after the user selects one and confirms the download.
- It does not start or stop the Ollama daemon.
- The scudo-ai CLI does not automatically delete models or user data. The explicit `scudo-ai purge` command can remove Ollama models and scudo-ai-specific configuration/cache directories after confirmation.
- File writes and shell commands require interactive approval.
- The model context window is capped at 8,192 tokens by default.
- Chat requests use a one-minute Ollama keep-alive, so an idle model is unloaded automatically instead of occupying memory indefinitely.
- On macOS, scudo-ai checks `memory_pressure -Q` before launching a model. It requires at least 40% system-wide free memory for models up to 4 GiB, then adds 5 percentage points for each additional 4 GiB of model weights (capped at 95%). If the reading is below the model-specific threshold, scudo-ai refuses to start the chat.

## macOS memory guard

Before starting a chat, scudo-ai reads the system-wide free-memory percentage from macOS `memory_pressure -Q`. Models up to 4 GiB require at least 40% free memory. For each additional 4 GiB of model size, the required margin increases by 5 percentage points, up to 95%. If the check cannot be run or parsed, scudo-ai fails closed rather than launching a model without a reliable reading. This check is macOS-only; other operating systems are unaffected.

## Cleanup

Cleanup is built into the Go CLI:

```sh
./scudo-ai purge --runtime --dry-run
./scudo-ai purge --runtime
./scudo-ai purge --dry-run
./scudo-ai purge
```

By default, `purge` unloads models currently loaded in Ollama to release runtime memory (including the in-memory KV cache), removes every model from the configured Ollama instance, and removes scudo-ai configuration and scudo-ai-specific cache directories. Use `--runtime` to only unload models and release runtime memory, `--models` to remove model files, `--config` or `--cache` to select scudo-ai data, and `--dry-run` to preview. Runtime unloading does not delete model files; chat requests also use a one-minute keep-alive so idle models are unloaded automatically. Removing models affects every application that shares the Ollama instance. Destructive operations require an interactive terminal and the exact confirmation `PURGE`. The command never stops Ollama, deletes Ollama shared cache files or logs, or touches other applications' data or project workspaces. Ollama may recreate runtime memory the next time a model is used.

## License

See the repository license, if present.
