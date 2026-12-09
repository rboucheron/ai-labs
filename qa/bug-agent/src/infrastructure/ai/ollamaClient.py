import base64
import json
from pathlib import Path

import requests

from src.domain.agentRequest import AgentRequest
from src.domain.errors import AgentCallError
from src.domain.tokenUsage import AgentCallUsage, UsageReport
from src.infrastructure.config.appConfig import OllamaConfig

_NANOSECONDS_PER_MILLISECOND = 1_000_000


class OllamaClient:
    def __init__(self, config: OllamaConfig, usage_report: UsageReport) -> None:
        self._config = config
        self._usage_report = usage_report

    def run(self, request: AgentRequest) -> dict:
        response = self._post_chat(request)
        self._record_usage(request, response)

        if response.get("done_reason") == "length":
            raise AgentCallError(
                f"[{request.agent_name}] answer cut off: context too small, "
                f"increase OLLAMA_CONTEXT_SIZE (currently {self._config.context_size})."
            )
        content = response.get("message", {}).get("content", "")
        try:
            return json.loads(content)
        except json.JSONDecodeError as error:
            raise AgentCallError(
                f"[{request.agent_name}] non-JSON answer: {content[:300]}"
            ) from error

    def _post_chat(self, request: AgentRequest) -> dict:
        payload = {
            "model": request.model,
            "messages": self._build_messages(request),
            "format": request.output_schema,
            "stream": False,
            "options": {"num_ctx": self._config.context_size, "temperature": 0},
        }
        try:
            response = requests.post(
                f"{self._config.url}/api/chat",
                json=payload,
                timeout=self._config.timeout_seconds,
            )
        except requests.ConnectionError as error:
            raise AgentCallError(
                f"[{request.agent_name}] Ollama unreachable at {self._config.url}: start it with `ollama serve`."
            ) from error
        except requests.Timeout as error:
            raise AgentCallError(f"[{request.agent_name}] timed out") from error

        if response.status_code == 404:
            raise AgentCallError(
                f"[{request.agent_name}] model {request.model} not found: run `ollama pull {request.model}`."
            )
        if not response.ok:
            raise AgentCallError(
                f"[{request.agent_name}] Ollama {response.status_code}: {response.text[:500]}"
            )
        return response.json()

    @staticmethod
    def _build_messages(request: AgentRequest) -> list[dict]:
        messages: list[dict] = [{"role": "system", "content": request.system_prompt}]
        for frame in request.images:
            messages.append(
                {
                    "role": "user",
                    "content": f"Frame {frame.index} — t={frame.timestamp_seconds:.1f}s",
                    "images": [
                        base64.b64encode(Path(frame.path).read_bytes()).decode("ascii")
                    ],
                }
            )
        messages.append({"role": "user", "content": request.user_prompt})
        return messages

    def _record_usage(self, request: AgentRequest, response: dict) -> None:
        self._usage_report.record(
            AgentCallUsage(
                agent_name=request.agent_name,
                model=f"ollama:{request.model}",
                input_tokens=int(response.get("prompt_eval_count") or 0),
                output_tokens=int(response.get("eval_count") or 0),
                cache_creation_tokens=0,
                cache_read_tokens=0,
                cost_usd=0.0,
                duration_ms=int(response.get("total_duration") or 0)
                // _NANOSECONDS_PER_MILLISECOND,
            )
        )
