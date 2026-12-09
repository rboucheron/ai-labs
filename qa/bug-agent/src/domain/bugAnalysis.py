from dataclasses import dataclass


@dataclass(frozen=True)
class FrameDescription:
    frame_index: int
    timestamp_seconds: float
    description: str


@dataclass(frozen=True)
class VisualObservation:
    summary: str
    frames: list[FrameDescription]

    def as_text(self) -> str:
        lines = [f"Summary: {self.summary}", ""]
        for frame in self.frames:
            lines.append(
                f"- Frame {frame.frame_index} ({frame.timestamp_seconds:.1f}s): {frame.description}"
            )
        return "\n".join(lines)


@dataclass(frozen=True)
class AnomalyReport:
    abnormal_behavior: str
    probable_expected_behavior: str
    evidence_frame_index: int
