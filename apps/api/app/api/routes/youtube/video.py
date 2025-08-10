from fastapi import APIRouter, Request
from pydantic import BaseModel

from scraping_platform.models.response import APIResponseModel

from app.utils.error_handling.exceptions import InternalServerError, ValidationError

from helpers.youtube.download_youtube_video import download_youtube_video_pytube

from utils.logger import setup_logger

logger = setup_logger(__name__)

router = APIRouter()


class VideoRequest(BaseModel):
    url: str


@router.post("/youtube/video", response_model=APIResponseModel)
async def get_youtube_video(request: Request):
    try:
        url = request.get("url")
        if not url:
            raise ValidationError(
                message="URL is required",
                type="VALIDATION_ERROR",
                code="MISSING_URL",
                param="url",
            )
        video_response = await download_youtube_video_pytube(url=url)
        if not video_response.success:
            raise InternalServerError(
                message=video_response.error.message,
                type=video_response.error.type,
                code=video_response.error.code,
                param=video_response.error.param,
            )
        return APIResponseModel(
            success=video_response.success,
            message=video_response.message,
            data=video_response.data,
        ).to_dict()
    except ValidationError as ve:
        logger.error(f"Validation error: {ve.message}")
        raise ve
    except InternalServerError as ise:
        logger.error(f"Internal server error: {ise.message}")
        raise ise
    except Exception as e:
        logger.error(f"Unexpected error getting YouTube video: {str(e)}")
        raise InternalServerError(
            message="Unexpected error getting YouTube video",
            type="INTERNAL_SERVER_ERROR",
            code="UNKNOWN_ERROR",
        )
