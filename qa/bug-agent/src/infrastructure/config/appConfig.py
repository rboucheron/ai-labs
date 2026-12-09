import os
from dataclasses import dataclass
from enum import Enum
from pathlib import Path

from dotenv import load_dotenv

from src.domain.errors import ConfigurationError


class AiProvider(Enum):
    CLAUDE = "claude"
    OLLAMA = "ollama"


@dataclass(frozen=True)
class AgentSettings:
    provider: AiProvider
    model: str


@dataclass(frozen=True)
class AgentsConfig:
    vision: AgentSettings
    analysis: AgentSettings
    label: AgentSettings
    writer: AgentSettings


@dataclass(frozen=True)
class GitlabConfig:
    url: str
    token: str
    project_id: str
    preferred_bug_label: str | None


@dataclass(frozen=True)
class ClaudeConfig:
    executable: str
    bare_mode: bool
    timeout_seconds: int


@dataclass(frozen=True)
class OllamaConfig:
    url: str
    context_size: int
    timeout_seconds: int


@dataclass(frozen=True)
class MediaConfig:
    max_frames: int
    min_frame_interval_seconds: float
    frame_width: int


@dataclass(frozen=True)
class AppConfig:
    gitlab: GitlabConfig
    agents: AgentsConfig
    claude: ClaudeConfig
    ollama: OllamaConfig
    media: MediaConfig
    runs_dir: Path


_DEFAULT_MODELS: dict[str, dict[AiProvider, str]] = {
    "VISION": {AiProvider.CLAUDE: "sonnet", AiProvider.OLLAMA: "qwen2.5vl:7b"},
    "ANALYSIS": {AiProvider.CLAUDE: "sonnet", AiProvider.OLLAMA: "gemma3:12b"},
    "LABEL": {AiProvider.CLAUDE: "haiku", AiProvider.OLLAMA: "gemma3:12b"},
    "WRITER": {AiProvider.CLAUDE: "sonnet", AiProvider.OLLAMA: "gemma3:12b"},
}


def _required(name: str) -> str:
    value = os.getenv(name, "").strip()
    if not value:
        raise ConfigurationError(f"The environment variable {name} is required (see .env.example).")
    return value


def _optional(name: str, default: str) -> str:
    return os.getenv(name, "").strip() or default


def _agent_settings(key: str) -> AgentSettings:
    provider_name = _optional(f"AI_PROVIDER_{key}", AiProvider.CLAUDE.value).lower()
    try:
        provider = AiProvider(provider_name)
    except ValueError as error:
        choices = ", ".join(p.value for p in AiProvider)
        raise ConfigurationError(
            f"AI_PROVIDER_{key}={provider_name} is unknown (allowed values: {choices})."
        ) from error
    model = _optional(f"{provider.name}_MODEL_{key}", _DEFAULT_MODELS[key][provider])
    return AgentSettings(provider=provider, model=model)


def load_config(env_file: Path | None = None) -> AppConfig:
    load_dotenv(env_file)
    return AppConfig(
        gitlab=GitlabConfig(
            url=_required("GITLAB_URL").rstrip("/"),
            token=_required("GITLAB_TOKEN"),
            project_id=_required("GITLAB_PROJECT_ID"),
            preferred_bug_label=os.getenv("GITLAB_BUG_LABEL") or None,
        ),
        agents=AgentsConfig(
            vision=_agent_settings("VISION"),
            analysis=_agent_settings("ANALYSIS"),
            label=_agent_settings("LABEL"),
            writer=_agent_settings("WRITER"),
        ),
        claude=ClaudeConfig(
            executable=_optional("CLAUDE_EXECUTABLE", "claude"),
            bare_mode=_optional("CLAUDE_BARE_MODE", "false").lower() == "true",
            timeout_seconds=int(_optional("CLAUDE_TIMEOUT_SECONDS", "600")),
        ),
        ollama=OllamaConfig(
            url=_optional("OLLAMA_URL", "http://localhost:11434").rstrip("/"),
            context_size=int(_optional("OLLAMA_CONTEXT_SIZE", "32768")),
            timeout_seconds=int(_optional("OLLAMA_TIMEOUT_SECONDS", "900")),
        ),
        media=MediaConfig(
            max_frames=int(_optional("VIDEO_MAX_FRAMES", "12")),
            min_frame_interval_seconds=float(_optional("VIDEO_MIN_FRAME_INTERVAL_SECONDS", "1.0")),
            frame_width=int(_optional("FRAME_WIDTH", "1024")),
        ),
        runs_dir=Path(_optional("RUNS_DIR", "runs")),
    )
