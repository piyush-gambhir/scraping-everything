from fastapi import FastAPI, HTTPException
from fastapi.routing import APIRoute
from fastapi.exceptions import RequestValidationError
from contextlib import asynccontextmanager

from app.api.main import api_router
from app.config import settings

from utils.error_handling.handlers import (
    app_exception_handler,
    request_validation_exception_handler,
    unhandled_exception_handler,
)

from utils.logger import setup_logger

logger = setup_logger(__name__)


def custom_generate_unique_id(route: APIRoute) -> str:
    return f"{route.tags[0]}-{route.name}"


# @asynccontextmanager
# async def lifespan(app: FastAPI):
#     pass


app = FastAPI(
    title=getattr(settings, "PROJECT_NAME", "Data Scraper"),
    openapi_url=f"{getattr(settings, 'API_V1_STR', '/data-scraper/api/v1')}/openapi.json",
    generate_unique_id_function=custom_generate_unique_id,
)

app.include_router(api_router, prefix=settings.API_V1_STR)

app.add_exception_handler(HTTPException, app_exception_handler)
app.add_exception_handler(RequestValidationError, request_validation_exception_handler)
app.add_exception_handler(Exception, unhandled_exception_handler)
