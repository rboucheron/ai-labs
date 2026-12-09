from src.domain.ports import AiClient
from src.domain.tokenUsage import UsageReport
from src.infrastructure.ai.claudeCodeClient import ClaudeCodeClient
from src.infrastructure.ai.ollamaClient import OllamaClient
from src.infrastructure.config.appConfig import AgentSettings, AiProvider, AppConfig


class AiClientFactory:
    def __init__(self, config: AppConfig, usage_report: UsageReport) -> None:
        self._config = config
        self._usage_report = usage_report
        self._clients: dict[AiProvider, AiClient] = {}

    def client_for(self, settings: AgentSettings) -> AiClient:
        if settings.provider not in self._clients:
            self._clients[settings.provider] = self._create(settings.provider)
        return self._clients[settings.provider]

    def _create(self, provider: AiProvider) -> AiClient:
        if provider is AiProvider.CLAUDE:
            return ClaudeCodeClient(self._config.claude, self._usage_report)
        if provider is AiProvider.OLLAMA:
            return OllamaClient(self._config.ollama, self._usage_report)
        raise ValueError(f"Unsupported provider: {provider}")
