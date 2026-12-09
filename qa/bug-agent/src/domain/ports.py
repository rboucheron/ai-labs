from pathlib import Path
from typing import Protocol

from src.domain.agentRequest import AgentRequest
from src.domain.bugAnalysis import AnomalyReport, VisualObservation
from src.domain.bugTicket import BugTicket, CreatedIssue, IssueLabel
from src.domain.mediaFile import Frame, MediaFile


class AiClient(Protocol):
    def run(self, request: AgentRequest) -> dict: ...


class MediaInspector(Protocol):
    def inspect(self, path: Path) -> MediaFile: ...


class FrameExtractor(Protocol):
    def extract(self, media: MediaFile, output_dir: Path) -> list[Frame]: ...


class VisualDescriber(Protocol):
    def describe(self, frames: list[Frame], reporter_prompt: str) -> VisualObservation: ...


class AnomalyAnalyst(Protocol):
    def analyse(self, observation: VisualObservation, reporter_prompt: str) -> AnomalyReport: ...


class LabelSelector(Protocol):
    def select(self, labels: list[IssueLabel]) -> IssueLabel: ...


class TicketWriter(Protocol):
    def write(
        self,
        reporter_prompt: str,
        observation: VisualObservation,
        anomaly: AnomalyReport,
    ) -> BugTicket: ...


class IssueTracker(Protocol):
    def list_labels(self) -> list[IssueLabel]: ...

    def upload_file(self, path: Path) -> str:
        ...

    def create_issue(self, title: str, description: str, labels: list[str]) -> CreatedIssue: ...
