import threading
from dataclasses import asdict, dataclass, field


@dataclass(frozen=True)
class AgentCallUsage:
    agent_name: str
    model: str
    input_tokens: int
    output_tokens: int
    cache_creation_tokens: int
    cache_read_tokens: int
    cost_usd: float
    duration_ms: int

    @property
    def total_tokens(self) -> int:
        return (
            self.input_tokens
            + self.output_tokens
            + self.cache_creation_tokens
            + self.cache_read_tokens
        )


@dataclass
class UsageReport:
    calls: list[AgentCallUsage] = field(default_factory=list)
    _lock: threading.Lock = field(default_factory=threading.Lock, repr=False)

    def record(self, usage: AgentCallUsage) -> None:
        with self._lock:
            self.calls.append(usage)

    @property
    def total_cost_usd(self) -> float:
        return sum(call.cost_usd for call in self.calls)

    @property
    def total_tokens(self) -> int:
        return sum(call.total_tokens for call in self.calls)

    def to_dict(self) -> dict:
        return {
            "calls": [
                {**asdict(call), "total_tokens": call.total_tokens} for call in self.calls
            ],
            "total_tokens": self.total_tokens,
            "total_input_tokens": sum(c.input_tokens for c in self.calls),
            "total_output_tokens": sum(c.output_tokens for c in self.calls),
            "total_cache_creation_tokens": sum(c.cache_creation_tokens for c in self.calls),
            "total_cache_read_tokens": sum(c.cache_read_tokens for c in self.calls),
            "total_cost_usd": round(self.total_cost_usd, 6),
        }
