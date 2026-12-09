import argparse
import json
import logging
import sys
from datetime import datetime
from pathlib import Path

from src.application.createBugReportUseCase import (
    BugReportRequest,
    CreateBugReportUseCase,
)
from src.domain.bugLabelPolicy import BugLabelPolicy
from src.domain.errors import BugAgentError
from src.domain.tokenUsage import UsageReport
from src.infrastructure.ai.agents.anomalyAnalystAgent import AnomalyAnalystAgent
from src.infrastructure.ai.agents.labelSelectorAgent import LabelSelectorAgent
from src.infrastructure.ai.agents.ticketWriterAgent import TicketWriterAgent
from src.infrastructure.ai.agents.visualDescriberAgent import VisualDescriberAgent
from src.infrastructure.ai.aiClientFactory import AiClientFactory
from src.infrastructure.config.appConfig import AppConfig, load_config
from src.infrastructure.gitlab.gitlabClient import GitlabClient
from src.infrastructure.media.ffmpegFrameExtractor import FfmpegFrameExtractor
from src.infrastructure.media.mediaInspector import MediaInspector


def parse_arguments(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        prog="bug-agent",
        description="Creates a bug ticket from a description and an image or a video.",
    )
    parser.add_argument(
        "-p", "--prompt", required=True, help="The bug as described by the reporter."
    )
    parser.add_argument(
        "-f", "--file", required=True, type=Path, help="Screenshot or video."
    )
    parser.add_argument(
        "--dry-run",
        action="store_true",
        help="Do everything except create the GitLab ticket.",
    )
    parser.add_argument(
        "--env", type=Path, default=None, help=".env file to load (default: ./.env)."
    )
    parser.add_argument("-v", "--verbose", action="store_true", help="Verbose logs.")
    return parser.parse_args(argv)


def build_use_case(
    config: AppConfig, usage_report: UsageReport
) -> CreateBugReportUseCase:
    ai_clients = AiClientFactory(config, usage_report)
    agents = config.agents
    return CreateBugReportUseCase(
        media_inspector=MediaInspector(),
        frame_extractor=FfmpegFrameExtractor(
            max_frames=config.media.max_frames,
            min_interval_seconds=config.media.min_frame_interval_seconds,
            frame_width=config.media.frame_width,
        ),
        visual_describer=VisualDescriberAgent(ai_clients.client_for(agents.vision), agents.vision.model),
        anomaly_analyst=AnomalyAnalystAgent(ai_clients.client_for(agents.analysis), agents.analysis.model),
        label_selector=LabelSelectorAgent(
            ai_clients.client_for(agents.label), agents.label.model
        ),
        ticket_writer=TicketWriterAgent(ai_clients.client_for(agents.writer), agents.writer.model),
        issue_tracker=GitlabClient(config.gitlab),
        label_policy=BugLabelPolicy(config.gitlab.preferred_bug_label),
    )


def print_usage(usage_report: UsageReport) -> None:
    print("\nAI agent usage")
    print(
        f"{'agent':<18} {'model':<26} {'input':>8} {'output':>8} {'cache w':>9} {'cache r':>9} "
        f"{'time s':>8} {'cost $':>9}"
    )
    for call in usage_report.calls:
        print(
            f"{call.agent_name:<18} {call.model:<26} {call.input_tokens:>8} {call.output_tokens:>8} "
            f"{call.cache_creation_tokens:>9} {call.cache_read_tokens:>9} "
            f"{call.duration_ms / 1000:>8.1f} {call.cost_usd:>9.4f}"
        )
    print(
        f"{'TOTAL':<18} {'':<26} {usage_report.total_tokens:>36} tokens {'':>8} {usage_report.total_cost_usd:>9.4f} $"
    )


def main(argv: list[str] | None = None) -> int:
    args = parse_arguments(sys.argv[1:] if argv is None else argv)
    logging.basicConfig(
        level=logging.DEBUG if args.verbose else logging.INFO,
        format="%(asctime)s %(levelname)-7s %(message)s",
        datefmt="%H:%M:%S",
    )
    usage_report = UsageReport()
    try:
        config = load_config(args.env)
        run_dir = config.runs_dir / datetime.now().strftime("%Y%m%d-%H%M%S")
        use_case = build_use_case(config, usage_report)
        result = use_case.execute(
            BugReportRequest(
                reporter_prompt=args.prompt,
                media_path=args.file.expanduser().resolve(),
                run_dir=run_dir,
                dry_run=args.dry_run,
            )
        )
    except BugAgentError as error:
        logging.error("%s", error)
        print_usage(usage_report)
        return 1

    (run_dir / "usage.json").write_text(
        json.dumps(usage_report.to_dict(), indent=2), encoding="utf-8"
    )
    (run_dir / "issue.md").write_text(result.description_markdown, encoding="utf-8")

    print(f"\nTitle  : {result.ticket.title}")
    print(f"Label  : {result.label.name}")
    if result.issue:
        print(f"Ticket : {result.issue.url}")
    else:
        print(f"Ticket not created (--dry-run) — preview: {run_dir / 'issue.md'}")
    print_usage(usage_report)
    print(f"Run details: {run_dir}")
    return 0
