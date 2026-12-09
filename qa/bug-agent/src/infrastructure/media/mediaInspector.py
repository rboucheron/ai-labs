import json
import subprocess
from pathlib import Path

from src.domain.errors import UnsupportedMediaError
from src.domain.mediaFile import MediaFile, MediaType

_IMAGE_SIGNATURES: list[tuple[bytes, str]] = [
    (b"\x89PNG\r\n\x1a\n", "image/png"),
    (b"\xff\xd8\xff", "image/jpeg"),
    (b"GIF87a", "image/gif"),
    (b"GIF89a", "image/gif"),
]


class MediaInspector:
    def __init__(self, ffprobe_executable: str = "ffprobe") -> None:
        self._ffprobe = ffprobe_executable

    def inspect(self, path: Path) -> MediaFile:
        if not path.is_file():
            raise UnsupportedMediaError(f"File not found: {path}")

        image_mime = self._detect_image(path)
        if image_mime:
            return MediaFile(path=path, media_type=MediaType.IMAGE, mime_type=image_mime)

        if self._has_video_stream(path):
            return MediaFile(path=path, media_type=MediaType.VIDEO, mime_type="video/*")

        raise UnsupportedMediaError(
            f"{path.name} is neither an image (png, jpeg, gif, webp) nor a video ffprobe can read."
        )

    @staticmethod
    def _detect_image(path: Path) -> str | None:
        with path.open("rb") as file:
            header = file.read(16)
        if header[:4] == b"RIFF" and header[8:12] == b"WEBP":
            return "image/webp"
        for signature, mime_type in _IMAGE_SIGNATURES:
            if header.startswith(signature):
                return mime_type
        return None

    def _has_video_stream(self, path: Path) -> bool:
        result = subprocess.run(
            [self._ffprobe, "-v", "error", "-show_streams", "-show_format", "-of", "json", str(path)],
            capture_output=True,
            text=True,
        )
        if result.returncode != 0:
            return False
        probe = json.loads(result.stdout or "{}")
        duration = float(probe.get("format", {}).get("duration", 0) or 0)
        has_video = any(stream.get("codec_type") == "video" for stream in probe.get("streams", []))
        return has_video and duration > 0
