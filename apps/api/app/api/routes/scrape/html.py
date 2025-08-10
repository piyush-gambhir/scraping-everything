from fastapi import APIRouter, Request
from pydantic import BaseModel

from scraping_platform.models.response import APIResponseModel
from app.utils.error_handling.exceptions import ValidationError, InternalServerError

from utils.logger import setup_logger
from utils.url import is_valid_url


from scrapers.html import scrape_html

logger = setup_logger(__name__)

router = APIRouter()


class ScrapeHTMLRequest(BaseModel):
    url: str
    clean: bool = False


@router.get("/scrape/html", response_model=APIResponseModel)
async def scrap_html(request: Request):
    try:
        url = request.query_params.get("url")
        clean = request.query_params.get("clean") or False
        clean = True if clean == "true" else False if clean == "false" else False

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

        if clean not in [True, False, None]:
            raise ValidationError(
                message="Invalid clean value",
                type="VALIDATION_ERROR",
                code="INVALID_CLEAN_VALUE",
            )

        html = await scrape_html(url=url, clean=clean)
        if not html.get("success"):
            raise InternalServerError(
                message=html.get("error").get("message"),
                type=html.get("error").get("type"),
                code=html.get("error").get("code"),
            )
        return APIResponseModel(
            success=html.get("success"),
            message=html.get("message"),
            data=html.get("data"),
        )
    except Exception as e:
        logger.error(f"Error scraping HTML: {str(e)}")
        raise InternalServerError(
            message="Internal server error",
            type="INTERNAL_SERVER_ERROR",
            code="UNHANDLED_ERROR",
        )
