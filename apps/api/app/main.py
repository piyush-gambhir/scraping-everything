from fastapi import FastAPI, HTTPException
from fastapi.routing import APIRoute
from fastapi.exceptions import RequestValidationError
from contextlib import asynccontextmanager

from app.api.main import api_router
from app.config import settings
from app.api.dependencies import cleanup_dependencies

from utils.error_handling.handlers import (
    app_exception_handler,
    request_validation_exception_handler,
    unhandled_exception_handler,
)

from utils.logging_config import setup_logging
from utils.logger import setup_logger


# Initialize structured logging as early as possible
setup_logging()
logger = setup_logger(__name__)


def custom_generate_unique_id(route: APIRoute) -> str:
    return f"{route.tags[0]}-{route.name}"


@asynccontextmanager
async def lifespan(app: FastAPI):
    # Startup: currently nothing explicit since dependencies lazy-init
    try:
        yield
    finally:
        # Shutdown: cleanup shared dependencies
        await cleanup_dependencies()


app = FastAPI(
    title=settings.app_name,
    openapi_url=f"{settings.api_v1_str}/openapi.json",
    generate_unique_id_function=custom_generate_unique_id,
    lifespan=lifespan,
)

app.include_router(api_router, prefix=settings.api_v1_str)

app.add_exception_handler(HTTPException, app_exception_handler)
app.add_exception_handler(RequestValidationError, request_validation_exception_handler)
app.add_exception_handler(Exception, unhandled_exception_handler)
