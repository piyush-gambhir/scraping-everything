import asyncio

try:
    from youtube_transcript_api import YouTubeTranscriptApi
except ModuleNotFoundError as e:  # pragma: no cover - optional dep
    raise ImportError(
        "youtube-transcript-api is required for this helper. Install with 'pip install youtube-transcript-api'"
    ) from e

from utils.logger import setup_logger

from app.models.response import ScriptResponseModel, ErrorResponse

logger = setup_logger(__name__)


def get_youtube_video_id(url: str) -> str:
    if "v=" in url:
        return url.split("v=")[1].split("&")[0]
    if "youtu.be/" in url:
        return url.split("youtu.be/")[1].split("?")[0]
    return url


async def get_transcript_youtube_transcript_api(video_url, languages=None):
    """
    Fetches the transcript for a given YouTube video ID.

    Args:
        video_url (str): The YouTube video URL.
        languages (list): List of language codes to prioritize for the transcript.

    Returns:
        dict: The transcript text.
    """
    try:
        logger.info(f"Fetching transcript for video URL: {video_url}")
        video_id = get_youtube_video_id(video_url)
        logger.info(f"Fetching transcript for video ID: {video_id}")
        transcript = await asyncio.to_thread(YouTubeTranscriptApi().fetch, video_id, languages=languages or ["en"])
        logger.info(f"Transcript fetched successfully for video ID: {video_id}")
        transcript_text = " ".join(entry.text for entry in transcript)
        logger.debug(f"Transcript text: {transcript_text}")
        return ScriptResponseModel(
            success=True,
            message="Transcript fetched successfully",
            data={
                "transcript": transcript_text,
            },
        ).to_dict()

    except Exception as e:
        logger.error("Error fetching transcript: %s", e)
        return ScriptResponseModel(
            success=False,
            error=ErrorResponse(
                message=f"Error fetching transcript: {e}",
                type="SERVER_ERROR",
                param=None,
                code="500",
            ),
        ).to_dict()
