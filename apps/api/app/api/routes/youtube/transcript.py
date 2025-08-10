from fastapi import APIRouter, Request
from pydantic import BaseModel
from typing import List, Optional

from utils.logger import setup_logger
from scraping_platform.models.response import APIResponseModel
from helpers.youtube.extract_youtube_video_transcript import (
    get_transcript_youtube_transcript_api,
)

from app.utils.error_handling.exceptions import InternalServerError, ValidationError

logger = setup_logger(__name__)

router = APIRouter()


@router.get("/youtube/transcript", response_model=APIResponseModel)
async def get_youtube_transcript(request: Request):
    try:
        url = request.query_params.get("url")
        languages = request.query_params.get("languages")
        if not url:
            raise ValidationError(
                message="URL is required",
                type="VALIDATION_ERROR",
                code="MISSING_URL",
                param="url",
            )
        transcript = await get_transcript_youtube_transcript_api(
            video_url=url, languages=languages
        )
        if not transcript.get("success"):
            raise InternalServerError(
                message=transcript.get("message"),
                type="INTERNAL_SERVER_ERROR",
                code="TRANSCRIPT_API_FAILURE",
            )
        return APIResponseModel(
            success=transcript.get("success"),
            message=transcript.get("message"),
            data=transcript.get("data"),
        ).to_dict()
    except ValidationError as ve:
        logger.error(f"Validation error: {ve.message}")
        raise ve
    except InternalServerError as ise:
        logger.error(f"Internal server error: {ise.message}")
        raise ise
    except Exception as e:
        logger.error(f"Unexpected error getting YouTube transcript: {str(e)}")
        raise InternalServerError(
            message="Error getting YouTube transcript",
            type="INTERNAL_SERVER_ERROR",
            code="UNKNOWN_ERROR",
        )
