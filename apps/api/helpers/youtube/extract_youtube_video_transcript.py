from youtube_transcript_api import YouTubeTranscriptApi

from utils.logger import setup_logger

from scraping_platform.models.response import ScriptResponseModel, ErrorResponse

logger = setup_logger(__name__)


def get_youtube_video_id(url):
    return url.split("v=")[1]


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
        transcript = YouTubeTranscriptApi.get_transcript(video_id)
        logger.info(f"Transcript fetched successfully for video ID: {video_id}")
        transcript_text = " ".join([entry["text"] for entry in transcript])
        logger.debug(f"Transcript text: {transcript_text}")
        return ScriptResponseModel(
            success=True,
            message="Transcript fetched successfully",
            data={
                "transcript": transcript_text,
            },
        ).to_dict()

    except Exception as e:
        logger.error(f"Error fetching transcript: {e}")
        return ScriptResponseModel(
            success=False,
            error=ErrorResponse(
                message=f"Error fetching transcript: {e}",
                type="SERVER_ERROR",
                param=None,
                code="500",
            ),
        ).to_dict()
