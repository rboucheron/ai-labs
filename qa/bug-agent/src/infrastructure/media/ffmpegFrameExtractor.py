import shutil
import subprocess
from pathlib import Path

from src.domain.errors import FrameExtractionError
from src.domain.mediaFile import Frame, MediaFile


class FfmpegFrameExtractor:
    def __init__(
        self,
        max_frames: int,
        min_interval_seconds: float,
        frame_width: int,
        ffmpeg_executable: str = "ffmpeg",
        ffprobe_executable: str = "ffprobe",
    ) -> None:
        self._max_frames = max_frames
        self._min_interval = min_interval_seconds
        self._frame_width = frame_width
        self._ffmpeg = ffmpeg_executable
        self._ffprobe = ffprobe_executable

    def extract(self, media: MediaFile, output_dir: Path) -> list[Frame]:
        output_dir.mkdir(parents=True, exist_ok=True)
        if not media.is_video:
            return [self._prepare_image(media, output_dir)]

        duration = self._read_duration(media.path)
        interval = max(duration / self._max_frames, self._min_interval)
        pattern = output_dir / "frame_%03d.jpg"
        command = [
            self._ffmpeg, "-loglevel", "error", "-y",
            "-ss", f"{interval / 2:.3f}",
            "-i", str(media.path),
            "-vf", f"fps=1/{interval:.3f},scale='min({self._frame_width},iw)':-2",
            "-frames:v", str(self._max_frames),
            "-q:v", "4",
            str(pattern),
        ]
        self._run(command)

        frame_paths = sorted(output_dir.glob("frame_*.jpg"))
        if not frame_paths:
            raise FrameExtractionError("ffmpeg extracted no frame from the video.")
        return [
            Frame(index=i, path=path, timestamp_seconds=interval / 2 + (i - 1) * interval)
            for i, path in enumerate(frame_paths, 1)
        ]

    def _prepare_image(self, media: MediaFile, output_dir: Path) -> Frame:
        target = output_dir / "frame_001.jpg"
        command = [
            self._ffmpeg, "-loglevel", "error", "-y",
            "-i", str(media.path),
            "-vf", f"scale='min({self._frame_width},iw)':-2",
            "-q:v", "3",
            str(target),
        ]
        try:
            self._run(command)
            return Frame(index=1, path=target, timestamp_seconds=0.0)
        except FrameExtractionError:
            copy = output_dir / f"frame_001{media.path.suffix}"
            shutil.copy(media.path, copy)
            return Frame(index=1, path=copy, timestamp_seconds=0.0, mime_type=media.mime_type)

    def _read_duration(self, path: Path) -> float:
        result = subprocess.run(
            [self._ffprobe, "-v", "error", "-show_entries", "format=duration",
             "-of", "default=noprint_wrappers=1:nokey=1", str(path)],
            capture_output=True,
            text=True,
        )
        try:
            return float(result.stdout.strip())
        except ValueError as error:
            raise FrameExtractionError(f"Unreadable video duration: {result.stderr.strip()}") from error

    @staticmethod
    def _run(command: list[str]) -> None:
        result = subprocess.run(command, capture_output=True, text=True)
        if result.returncode != 0:
            raise FrameExtractionError(f"ffmpeg failed: {result.stderr.strip()}")
