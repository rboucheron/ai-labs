# ia-cli

ia-cli is a lightweight Go CLI for working with local language models through [Ollama](https://ollama.com). It provides a conversational coding and QA assistant with workspace-aware tools and explicit approval for file writes and shell commands.

The CLI uses Cobra, and the backend is written in Go. The optional local web interface uses Preact and Vite.

## Requirements

- Go 1.24 or later
- Ollama installed and running
- Node.js and npm (only to build the optional web interface)

## Choose a 4B model

Start Ollama, then launch the interactive model selector:

```sh
ollama serve
./ia-cli models
```

ia-cli displays the curated catalogue and every other model already installed in your Ollama instance. Select a model to download it with a Bubble Tea progress screen and save it as the default. The final entry, **＋ Add a model from URL**, accepts a direct HTTP(S) URL to a downloadable `.gguf` file. ia-cli checks that the URL is reachable, downloads the GGUF to a temporary file, uploads it to Ollama's blob API, then creates the model through `/api/create`. The Bubble Tea screen displays download, upload, and import progress. The temporary file is removed after the import, and ia-cli verifies that Ollama registered the model before adding it to the installed-model list. Its local name is derived from the GGUF filename (prefixed with `custom-`). Custom models are treated as chat-only until their capabilities are explicitly known. Use `./ia-cli models --list` to print available models without selecting one. Listing works even when Ollama is offline; installed status is then unavailable.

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

The following official Ollama models are also listed for reference, but cannot be selected as ia-cli chat models because they return decisions or scores instead of conversational answers:

- `d3:4b`
- `tev1:4b`
- `pplx-decider-flash:4b`

The catalogue is a curated snapshot of official Ollama Library entries with an exact `:4b` tag. It does not attempt to index every third-party community fine-tune. Gemma E4B is not included because its Ollama tag is `:e4b`, not `:4b`.

Models without advertised tool calling can still chat, but ia-cli disables workspace tools for those sessions. You can also force a strict chat-only session with `./ia-cli chat --chat-only`, regardless of the selected model. You can use any other model already installed in Ollama with `./ia-cli chat --model MODEL_NAME`.

## Set up Claude Code with Qwen 3.5 9B

Run `./ia-cli setup claude` to download `qwen3.5:9b`, create the local
`qwen3.5:9b-32k` profile with `num_ctx` fixed at 32,768, and launch Claude Code
against the configured Ollama endpoint. The command checks Ollama first and,
on macOS, requires at least 60% system-wide free memory before downloading and
checks again before preparing the profile. Press Ctrl+C in the download screen
to cancel. Claude Code must already be installed and available as `claude` on
`PATH`; if missing, the model remains downloaded and the command prints install
instructions.

## Build

From the repository root, the Invoke tasks can run these commands:

```sh
inv test
inv build
```

`inv build` creates the `ia-cli/ia-cli` executable. The equivalent direct Go commands, from this directory, are:

```sh
go test ./...
go vet ./...
go build -ldflags="-s -w" -o ia-cli ./cmd/ia-cli
```

## Usage

The CLI is built with Cobra. Run `./ia-cli --help` for the command list or
`./ia-cli <command> --help` for a command's options and examples. Running
`./ia-cli` with no arguments starts chat.

```sh
./ia-cli --help
./ia-cli chat --help
./ia-cli models
./ia-cli models --list
./ia-cli chat
./ia-cli chat --model qwen3.5:4b --workspace .
./ia-cli chat --chat-only
./ia-cli chat --orchestrator --workspace .
./ia-cli chat --skill playwright
./ia-cli setup claude
./ia-cli web
./ia-cli web --addr 127.0.0.1:8080 --workspace .
./ia-cli config
./ia-cli version
```

### Commands

| Command | Description |
| --- | --- |
| `chat` | Start an interactive coding and QA chat. Options: `--model`, `--think`, `--workspace`, `--chat-only`, `--orchestrator`, and `--skill`. |
| `web` | Start the local web interface. Options: `--model`, `--think`, `--workspace`, `--addr`, and `--web-dir`. |
| `models` | Select or import an Ollama model; `--list` prints the available catalogue. |
| `setup claude` | Download Qwen 3.5 9B, create a 32k-context local Ollama profile, and launch Claude Code. |
| `max-tokens` | Show the current Ollama context limit or set it with `--set-tokens N`. |
| `purge` | Unload models and optionally remove model files or ia-cli data. Options: `--runtime`, `--models`, `--config`, `--cache`, and `--dry-run`. |
| `ticket` | Manage the local backlog with `init`, `create`, `import`, `subtask add`, `edit`, `list`, `run`, and `run-all`. Each subcommand has its own `--help`; `backlog` and `night-shift` are aliases for `list` and `run-all`. |
| `config` | Show the active model and Ollama host. |
| `version` | Print the ia-cli version. |

`./ia-cli completion --help` documents Cobra's shell-completion generator.

## Local web interface

ia-cli can expose the same local Ollama agent through a lightweight Preact chat interface. The Go server serves the built frontend and provides the chat API; no Node.js server is needed at runtime.

Build the interface once from the `ia-cli` directory:

```sh
cd web
npm install
npm run build
cd ..
```

Then start ia-cli from the `ia-cli` directory:

```sh
./ia-cli web
```

Open [http://127.0.0.1:4173](http://127.0.0.1:4173). The default workspace is the current directory. Use `--workspace PATH` to select another workspace, `--model NAME` to override the configured model, `--think` to enable thinking mode, `--addr HOST:PORT` to change the listening address, or `--web-dir PATH` to select another built frontend directory.

The web interface follows the Foliode chat layout: a centered conversation, restrained message styling, suggestion prompts, a compact composer, and clear loading states. It is built with Preact and has no UI framework dependency.

File writes and shell commands pause the assistant and display an approval card in the conversation. The action only runs after you approve it. Rejecting an action returns a cancellation result to the model. The web server accepts loopback requests only, even if a non-loopback listen address is configured. Conversation history stays in memory and is cleared when the server stops or when you start a new conversation.

The browser interface is local-only. It does not expose a public endpoint and does not add authentication because it is restricted to the local machine. Do not change the loopback protection if you do not understand the security implications.

## Configuration

| Variable | Description | Default |
| --- | --- | --- |
| `IA_CLI_MODEL` | Default model override | Saved model or `qwen3.5:4b` |
| `OLLAMA_HOST` | Ollama API base URL | `http://127.0.0.1:11434` |
| `IA_CLI_WEB_DIR` | Optional path to built web assets | `web/dist` |

The selected default model is stored in `~/.config/ia-cli/config.json`. The `IA_CLI_MODEL` environment variable takes precedence over the saved value. Existing `~/.config/qcode` settings and `QCODE_MODEL`/`QCODE_WEB_DIR` variables remain supported for compatibility.

## Terminal experience

ia-cli uses Bubble Tea and Lip Gloss for its terminal UI:

- A compact ASCII wordmark with a cyan / violet accent palette.
- Colored status messages, model selection, tool activity, and download progress.
- A lightweight thinking spinner while Ollama responds.
- Plain-text fallback when output is redirected, the terminal is dumb, or `NO_COLOR` is set.

The UI is built on the Go standard library and does not require a terminal styling framework.


## Chat-only mode

Start `./ia-cli chat --chat-only` to run a conversation without workspace capabilities. This explicit option overrides model tool-calling support: ia-cli does not register tool definitions with Ollama and does not create a workspace tool executor for the session. File listing, file reading, file writing, and shell-command execution are therefore unavailable; no approval prompt can enable them. The selected workspace path is ignored in this mode. The terminal displays a persistent `CHAT ONLY` warning. This is an application-level capability restriction, not an operating-system sandbox: the local Ollama service and the ia-cli process still run with the permissions of the user account.

## Orchestrator mode

Initialize the local ticket backlog once, then start the feature planner with a tool-calling model:

```sh
./ia-cli ticket init
./ia-cli chat --orchestrator --workspace .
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

**Important limitation:** this is an application-level command policy, not an operating-system sandbox. Approved commands such as `go test`, `npm run` or `make` can execute project-defined code with the permissions of the current macOS user. Review the exact command and only use trusted workspaces. For stronger isolation, run ia-cli inside a dedicated macOS account or an OS-level sandbox/container with restricted filesystem and network access.

## Workspace tools

Models with tool-calling support can request:

- `list_files`: list files in the selected workspace.
- `read_file`: read a workspace file.
- `write_file`: create or replace a workspace file after confirmation.
- `run_cmd`: execute a command in the workspace after confirmation.

The file tools reject paths outside the workspace, including paths that escape through existing symbolic links. Command execution does not invoke a shell; it accepts one validated executable and its arguments. Review every command carefully before approving it.

## Skills

Load a QA workflow explicitly with `--skill`. The selected prompt is embedded into the binary:

- `./ia-cli chat --skill playwright`
- `./ia-cli chat --skill maestro`
- `./ia-cli chat --skill triage`

## Session commands

- `/clear`: clear conversation history held in memory.
- `/exit`: exit ia-cli.

Conversation history is not persisted to disk by ia-cli.

## Safety and resource behavior

- ia-cli connects only to the configured Ollama HTTP endpoint.
- Models are downloaded only after the user selects one and confirms the download.
- It does not start or stop the Ollama daemon.
- The ia-cli CLI does not automatically delete models or user data. The explicit `ia-cli purge` command can remove Ollama models and ia-cli-specific configuration/cache directories after confirmation.
- File writes and shell commands require interactive approval.
- The model context window is capped at 8,192 tokens by default.
- Chat requests use a one-minute Ollama keep-alive, so an idle model is unloaded automatically instead of occupying memory indefinitely.
- On macOS, ia-cli checks `memory_pressure -Q` before launching a model. It requires at least 40% system-wide free memory for models up to 4 GiB, then adds 5 percentage points for each additional 4 GiB of model weights (capped at 95%). If the reading is below the model-specific threshold, ia-cli refuses to start the chat.

## macOS memory guard

Before starting a chat, ia-cli reads the system-wide free-memory percentage from macOS `memory_pressure -Q`. Models up to 4 GiB require at least 40% free memory. For each additional 4 GiB of model size, the required margin increases by 5 percentage points, up to 95%. If the check cannot be run or parsed, ia-cli fails closed rather than launching a model without a reliable reading. This check is macOS-only; other operating systems are unaffected.

## Cleanup

Cleanup is built into the Go CLI:

```sh
./ia-cli purge --runtime --dry-run
./ia-cli purge --runtime
./ia-cli purge --dry-run
./ia-cli purge
```

By default, `purge` unloads models currently loaded in Ollama to release runtime memory (including the in-memory KV cache), removes every model from the configured Ollama instance, and removes ia-cli configuration and ia-cli-specific cache directories. Use `--runtime` to only unload models and release runtime memory, `--models` to remove model files, `--config` or `--cache` to select ia-cli data, and `--dry-run` to preview. Runtime unloading does not delete model files; chat requests also use a one-minute keep-alive so idle models are unloaded automatically. Removing models affects every application that shares the Ollama instance. Destructive operations require an interactive terminal and the exact confirmation `PURGE`. The command never stops Ollama, deletes Ollama shared cache files or logs, or touches other applications' data or project workspaces. Ollama may recreate runtime memory the next time a model is used.

## License

See the repository license, if present.
