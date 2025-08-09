import asyncio
import structlog
from contextlib import asynccontextmanager

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware

from .config import settings
from .api.main import app as api_app
from .api.dependencies import cleanup_dependencies
from .monitoring.dashboard import router as dashboard_router
from .database.connection import init_database, close_database
from .utils.logging_config import setup_logging

# Setup structured logging
setup_logging()

logger = structlog.get_logger()


@asynccontextmanager
async def lifespan(app: FastAPI):
    """Manage application lifespan"""
    # Startup
    logger.info("Starting Intelligent Web Scraping Platform", version=settings.app_version)
    
    # Initialize database
    try:
        await init_database()
        logger.info("Database initialized successfully")
    except Exception as e:
        logger.error("Failed to initialize database", error=str(e))
        # Don't fail startup - allow app to run without database for development
    
    # Initialize Playwright browsers
    try:
        from playwright.async_api import async_playwright
        import os
        
        # Install browsers if needed (in production, this should be done during deployment)
        if not os.getenv("SKIP_BROWSER_INSTALL"):
            os.system("playwright install chromium")
            logger.info("Playwright browsers installed")
    except Exception as e:
        logger.warning("Failed to install browsers", error=str(e))
    
    logger.info("Application startup completed")
    
    yield
    
    # Shutdown
    logger.info("Shutting down Intelligent Web Scraping Platform")
    
    # Cleanup application dependencies
    await cleanup_dependencies()
    
    # Close database connections
    try:
        await close_database()
        logger.info("Database connections closed")
    except Exception as e:
        logger.error("Error closing database connections", error=str(e))
    
    logger.info("Shutdown completed")


# Create main application
app = FastAPI(
    title=settings.app_name,
    version=settings.app_version,
    description="Intelligent Web Scraping Platform with Multi-LLM Integration",
    lifespan=lifespan
)

# Add CORS middleware
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],  # Configure appropriately for production
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

# Mount API routes
app.mount("/api", api_app)

# Mount dashboard routes
app.include_router(dashboard_router)

# Root endpoint
@app.get("/")
async def root():
    """Root endpoint with platform information"""
    return {
        "name": settings.app_name,
        "version": settings.app_version,
        "status": "running",
        "api_docs": "/docs",
        "dashboard": "/dashboard",
        "api_base": "/api"
    }


if __name__ == "__main__":
    import uvicorn
    
    logger.info("Starting server", 
                host=settings.api_host, 
                port=settings.api_port,
                debug=settings.debug)
    
    uvicorn.run(
        "scraping_platform.main:app",
        host=settings.api_host,
        port=settings.api_port,
        workers=1 if settings.debug else settings.api_workers,
        reload=settings.debug,
        log_level=settings.log_level.lower()
    )