import json
import logging
from concurrent.futures import ThreadPoolExecutor
from dataclasses import asdict, dataclass
from pathlib import Path

from src.domain.bugAnalysis import AnomalyReport, VisualObservation
from src.domain.bugLabelPolicy import BugLabelPolicy
from src.domain.bugTicket import BugTicket, CreatedIssue, IssueLabel
from src.domain.errors import IssueTrackerError
from src.domain.mediaFile import Frame, MediaFile
from src.domain.ports import (
    AnomalyAnalyst,
    FrameExtractor,
    IssueTracker,
    LabelSelector,
    MediaInspector,
    TicketWriter,
    VisualDescriber,
)

logger = logging.getLogger(__name__)


@dataclass(frozen=True)
class BugReportRequest:
    reporter_prompt: str
    media_path: Path
    run_dir: Path
    dry_run: bool = False


@dataclass(frozen=True)
class BugReportResult:
    ticket: BugTicket
    label: IssueLabel
    description_markdown: str
    issue: CreatedIssue | None


@dataclass(frozen=True)
class _MediaAnalysis:
    frames: list[Frame]
    observation: VisualObservation
    anomaly: AnomalyReport


class CreateBugReportUseCase:
    def __init__(
        self,
        media_inspector: MediaInspector,
        frame_extractor: FrameExtractor,
        visual_describer: VisualDescriber,
        anomaly_analyst: AnomalyAnalyst,
        label_selector: LabelSelector,
        ticket_writer: TicketWriter,
        issue_tracker: IssueTracker,
        label_policy: BugLabelPolicy,
    ) -> None:
        self._media_inspector = media_inspector
        self._frame_extractor = frame_extractor
        self._visual_describer = visual_describer
        self._anomaly_analyst = anomaly_analyst
        self._label_selector = label_selector
        self._ticket_writer = ticket_writer
        self._issue_tracker = issue_tracker
        self._label_policy = label_policy

    def execute(self, request: BugReportRequest) -> BugReportResult:
        media = self._media_inspector.inspect(request.media_path)
        logger.info("Media detected: %s (%s)", media.path.name, media.media_type.value)

        with ThreadPoolExecutor(max_workers=2) as executor:
            label_future = executor.submit(self._resolve_bug_label)
            analysis_future = executor.submit(
                self._analyse_media, media, request.reporter_prompt, request.run_dir / "frames"
            )
            analysis = analysis_future.result()
            label = label_future.result()

        logger.info("Writing the ticket…")
        ticket = self._ticket_writer.write(request.reporter_prompt, analysis.observation, analysis.anomaly)
        self._save_json(request.run_dir / "analysis.json", {
            "observation": asdict(analysis.observation),
            "anomaly": asdict(analysis.anomaly),
            "ticket": asdict(ticket),
            "label": label.name,
        })

        if request.dry_run:
            description = ticket.to_markdown(self._local_evidence(media, analysis))
            logger.info("Dry run: no ticket created on GitLab.")
            return BugReportResult(ticket=ticket, label=label, description_markdown=description, issue=None)

        evidence = self._upload_evidence(media, analysis)
        description = ticket.to_markdown(evidence)
        issue = self._issue_tracker.create_issue(ticket.title, description, [label.name])
        return BugReportResult(ticket=ticket, label=label, description_markdown=description, issue=issue)

    def _analyse_media(self, media: MediaFile, reporter_prompt: str, frames_dir: Path) -> _MediaAnalysis:
        frames = self._frame_extractor.extract(media, frames_dir)
        logger.info("%d frame(s) ready — describing them…", len(frames))
        observation = self._visual_describer.describe(frames, reporter_prompt)
        logger.info("Analysing the abnormal behavior…")
        anomaly = self._anomaly_analyst.analyse(observation, reporter_prompt)
        return _MediaAnalysis(frames=frames, observation=observation, anomaly=anomaly)

    def _resolve_bug_label(self) -> IssueLabel:
        labels = self._issue_tracker.list_labels()
        if not labels:
            raise IssueTrackerError("The GitLab project has no labels.")
        label = self._label_policy.pick(labels)
        if label:
            logger.info("Label picked without AI: %s", label.name)
            return label
        logger.info("No label contains \"BUG\" — the AI picks among %d labels…", len(labels))
        label = self._label_selector.select(labels)
        logger.info("Label picked by the AI: %s", label.name)
        return label

    def _upload_evidence(self, media: MediaFile, analysis: _MediaAnalysis) -> list[str]:
        evidence: list[str] = []
        files = [media.path]
        key_frame = self._key_frame(analysis)
        if media.is_video and key_frame:
            files.insert(0, key_frame.path)
        for path in files:
            try:
                evidence.append(self._issue_tracker.upload_file(path))
            except IssueTrackerError as error:
                logger.warning("Attachment not uploaded (%s): %s", path.name, error)
        return evidence

    def _local_evidence(self, media: MediaFile, analysis: _MediaAnalysis) -> list[str]:
        key_frame = self._key_frame(analysis)
        paths = [key_frame.path] if media.is_video and key_frame else []
        return [f"`{path}`" for path in [*paths, media.path]]

    @staticmethod
    def _key_frame(analysis: _MediaAnalysis) -> Frame | None:
        by_index = {frame.index: frame for frame in analysis.frames}
        return by_index.get(analysis.anomaly.evidence_frame_index) or (
            analysis.frames[0] if analysis.frames else None
        )

    @staticmethod
    def _save_json(path: Path, content: dict) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(content, ensure_ascii=False, indent=2, default=str), encoding="utf-8")
