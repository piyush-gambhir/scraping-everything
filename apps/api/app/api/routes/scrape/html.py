from fastapi import APIRouter, Request

from app.models.response import APIResponseModel
from utils.error_handling.exceptions import AppException, ValidationError, InternalServerError

from utils.logger import setup_logger
from utils.url import is_valid_url


from scrapers.html import scrape_html

logger = setup_logger(__name__)

router = APIRouter()


@router.get("/scrape/html", response_model=APIResponseModel)
async def scrap_html(request: Request):
    try:
        url = request.query_params.get("url")
        clean = request.query_params.get("clean") == "true"

        if not url:
            raise ValidationError(
                message="URL is required",
                type="VALIDATION_ERROR",
                code="INVALID_URL",
                param="url",
            )

        if not is_valid_url(url):
            raise ValidationError(
                message="Invalid URL",
                type="VALIDATION_ERROR",
                code="INVALID_URL",
                param="url",
            )

        html = await scrape_html(url=url, clean=clean)
        if not html.get("success"):
            error = html["error"][0]
            raise InternalServerError(
                message=error["message"] if error["code"] != "UNHANDLED_ERROR" else "Internal server error",
                type=error["type"],
                code=error["code"],
            )
        return APIResponseModel(
            success=html.get("success"),
            message=html.get("message"),
            data=html.get("data"),
        )
    except AppException:
        raise
    except Exception as e:
        logger.error(f"Error scraping HTML: {str(e)}")
        raise InternalServerError(
            message="Internal server error",
            type="INTERNAL_SERVER_ERROR",
            code="UNHANDLED_ERROR",
        )
