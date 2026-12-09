import base64
import json
import subprocess
import tempfile
from pathlib import Path

from src.domain.agentRequest import AgentRequest
from src.domain.errors import AgentCallError
from src.domain.tokenUsage import AgentCallUsage, UsageReport
from src.infrastructure.config.appConfig import ClaudeConfig


class ClaudeCodeClient:
    def __init__(self, config: ClaudeConfig, usage_report: UsageReport) -> None:
        self._config = config
        self._usage_report = usage_report

    def run(self, request: AgentRequest) -> dict:
        command = self._build_command(request)
        message = self._build_message(request)
        with tempfile.TemporaryDirectory(prefix="bug-agent-") as isolated_dir:
            try:
                completed = subprocess.run(
                    command,
                    input=json.dumps(message) + "\n",
                    capture_output=True,
                    text=True,
                    cwd=isolated_dir,
                    timeout=self._config.timeout_seconds,
                )
            except subprocess.TimeoutExpired as error:
                raise AgentCallError(f"[{request.agent_name}] timed out") from error

        result = self._find_result_event(completed.stdout)
        if result is None:
            raise AgentCallError(
                f"[{request.agent_name}] no result from Claude Code "
                f"(exit code {completed.returncode}): {completed.stderr.strip()[-800:]}"
            )
        self._record_usage(request, result)

        if result.get("is_error") or result.get("subtype") != "success":
            raise AgentCallError(
                f"[{request.agent_name}] failed: {result.get('result')}"
            )
        return self._read_structured_output(request.agent_name, result)

    def _build_command(self, request: AgentRequest) -> list[str]:
        command = [
            self._config.executable,
            "--print",
            "--model",
            request.model,
            "--input-format",
            "stream-json",
            "--output-format",
            "stream-json",
            "--verbose",
            "--system-prompt",
            request.system_prompt,
            "--json-schema",
            json.dumps(request.output_schema),
            "--tools",
            "",
            "--strict-mcp-config",
            "--setting-sources",
            "",
            "--no-session-persistence",
        ]
        if self._config.bare_mode:
            command.append("--bare")
        return command

    @staticmethod
    def _build_message(request: AgentRequest) -> dict:
        content: list[dict] = []
        for frame in request.images:
            content.append(
                {
                    "type": "text",
                    "text": f"Frame {frame.index} — t={frame.timestamp_seconds:.1f}s",
                }
            )
            content.append(
                {
                    "type": "image",
                    "source": {
                        "type": "base64",
                        "media_type": frame.mime_type,
                        "data": base64.b64encode(Path(frame.path).read_bytes()).decode(
                            "ascii"
                        ),
                    },
                }
            )
        content.append({"type": "text", "text": request.user_prompt})
        return {"type": "user", "message": {"role": "user", "content": content}}

    @staticmethod
    def _find_result_event(stdout: str) -> dict | None:
        for line in reversed(stdout.splitlines()):
            try:
                event = json.loads(line)
            except json.JSONDecodeError:
                continue
            if event.get("type") == "result":
                return event
        return None

    def _record_usage(self, request: AgentRequest, result: dict) -> None:
        usage = result.get("usage", {})
        models = list((result.get("modelUsage") or {}).keys())
        self._usage_report.record(
            AgentCallUsage(
                agent_name=request.agent_name,
                model=", ".join(models) or request.model,
                input_tokens=usage.get("input_tokens", 0),
                output_tokens=usage.get("output_tokens", 0),
                cache_creation_tokens=usage.get("cache_creation_input_tokens", 0),
                cache_read_tokens=usage.get("cache_read_input_tokens", 0),
                cost_usd=float(result.get("total_cost_usd") or 0.0),
                duration_ms=int(result.get("duration_ms") or 0),
            )
        )

    @staticmethod
    def _read_structured_output(agent_name: str, result: dict) -> dict:
        structured = result.get("structured_output")
        if isinstance(structured, dict):
            return structured
        text = (result.get("result") or "").strip()
        if text.startswith("```"):
            text = text.split("\n", 1)[-1].rsplit("```", 1)[0]
        try:
            return json.loads(text)
        except json.JSONDecodeError as error:
            raise AgentCallError(
                f"[{agent_name}] non-JSON answer: {text[:300]}"
            ) from error
