from dataclasses import dataclass

from src.domain.mediaFile import Frame


@dataclass(frozen=True)
class AgentRequest:
    agent_name: str
    model: str
    system_prompt: str
    user_prompt: str
    output_schema: dict
    images: tuple[Frame, ...] = ()
