from fastapi import APIRouter

from app.api.routes.health_check import router as health_check_router
from app.api.routes.scrape.html import router as scrape_html_router
from app.api.routes.platform import router as platform_router
from app.api.routes.dashboard import router as dashboard_router

# youtube routes
from app.api.routes.youtube.transcript import router as youtube_transcript_router
from app.api.routes.youtube.video import router as youtube_video_router

# pdf routes
from app.api.routes.pdf.to_text import router as pdf_to_text_router

from utils.logger import setup_logger

logger = setup_logger(__name__)

api_router = APIRouter()


api_router.include_router(
    health_check_router, prefix="/health-check", tags=["health-check"]
)
api_router.include_router(scrape_html_router, tags=["scrape"])
api_router.include_router(youtube_transcript_router, tags=["youtube"])
api_router.include_router(youtube_video_router, tags=["youtube"])

api_router.include_router(pdf_to_text_router, tags=["pdf"])
api_router.include_router(platform_router)
api_router.include_router(dashboard_router)
