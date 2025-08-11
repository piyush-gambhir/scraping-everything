from fastapi import APIRouter
from pydantic import BaseModel

from app.models.response import APIResponseModel

from utils.error_handling.exceptions import InternalServerError, ValidationError

from helpers.youtube.download_youtube_video import download_youtube_video_pytube

from utils.logger import setup_logger

logger = setup_logger(__name__)

router = APIRouter()


class VideoRequest(BaseModel):
    url: str


@router.post("/youtube/video", response_model=APIResponseModel)
async def get_youtube_video(payload: VideoRequest):
    try:
        url = payload.url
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
        logger.error("Validation error: %s", ve.message)
        raise ve
    except InternalServerError as ise:
        logger.error("Internal server error: %s", ise.message)
        raise ise
    except Exception as e:
        logger.error("Unexpected error getting YouTube video: %s", str(e))
        raise InternalServerError(
            message="Unexpected error getting YouTube video",
            type="INTERNAL_SERVER_ERROR",
            code="UNKNOWN_ERROR",
        )
