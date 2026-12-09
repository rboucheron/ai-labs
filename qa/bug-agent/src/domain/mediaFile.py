from dataclasses import dataclass
from enum import Enum
from pathlib import Path


class MediaType(Enum):
    IMAGE = "image"
    VIDEO = "video"


@dataclass(frozen=True)
class MediaFile:
    path: Path
    media_type: MediaType
    mime_type: str

    @property
    def is_video(self) -> bool:
        return self.media_type is MediaType.VIDEO


@dataclass(frozen=True)
class Frame:
    index: int
    path: Path
    timestamp_seconds: float
    mime_type: str = "image/jpeg"
