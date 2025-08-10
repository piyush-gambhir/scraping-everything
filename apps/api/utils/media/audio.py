from __future__ import annotations

import os
from typing import Optional

from utils.logger import setup_logger

logger = setup_logger(__name__)

# Optional dependencies
try:  # noqa: SIM105
    import ffmpeg  # type: ignore[import-not-found]
except ModuleNotFoundError:  # pragma: no cover - optional dependency at runtime
    ffmpeg = None  # type: ignore[assignment]

try:  # noqa: SIM105
    from mutagen import File as MutagenFile  # type: ignore[import-not-found]
except ModuleNotFoundError:  # pragma: no cover - optional dependency at runtime
    MutagenFile = None  # type: ignore[assignment]


def get_audio_duration(audio_path: str) -> Optional[float]:
    """Return the duration (in seconds) of an audio file, if available."""
    if MutagenFile is None:
        logger.error("mutagen is not installed; cannot read audio duration")
        return None
    try:
        if not os.path.exists(audio_path):
            logger.error("Audio file not found: %s", audio_path)
            return None
        audio = MutagenFile(audio_path)
        return (
            float(audio.info.length) if audio and getattr(audio, "info", None) else None
        )
    except Exception as exc:  # noqa: BLE001
        logger.exception("Failed to read audio duration for %s: %s", audio_path, exc)
        return None


def convert_audio_format(
    input_audio_path: str,
    output_format: str = "mp3",
    output_dir: str = "./tmp/media/converted/audio",
) -> Optional[str]:
    """
    Convert an audio file to another format using ffmpeg.

    Returns the output file path on success, or None on failure.
    """
    if ffmpeg is None:
        logger.error("ffmpeg-python is not installed; cannot convert audio")
        return None
    try:
        if not os.path.exists(input_audio_path):
            logger.error("Input audio file not found: %s", input_audio_path)
            return None

        os.makedirs(output_dir, exist_ok=True)
        base_name = os.path.splitext(os.path.basename(input_audio_path))[0]
        output_path = os.path.join(output_dir, f"{base_name}.{output_format}")

        (
            ffmpeg.input(input_audio_path)
            .output(output_path, format=output_format)
            .overwrite_output()
            .run(capture_stdout=True, capture_stderr=True)
        )

        return output_path
    except ffmpeg.Error as e:  # type: ignore[attr-defined]
        # e.stderr is bytes
        try:
            stderr_text = e.stderr.decode()  # type: ignore[union-attr]
        except Exception:
            stderr_text = str(e)
        logger.error(
            "FFmpeg error while converting %s: %s", input_audio_path, stderr_text
        )
        return None
    except Exception as exc:  # noqa: BLE001
        logger.exception("Unexpected error converting audio: %s", exc)
        return None
