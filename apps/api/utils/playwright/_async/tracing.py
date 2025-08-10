from __future__ import annotations

from pathlib import Path
from typing import Optional
from playwright.async_api import BrowserContext

from utils.logger import setup_logger

logger = setup_logger(__name__)


async def start_tracing(
    context: BrowserContext,
    screenshots: bool = True,
    snapshots: bool = True,
    sources: bool = True,
) -> None:
    """Start Playwright tracing on the given context."""
    await context.tracing.start(
        screenshots=screenshots, snapshots=snapshots, sources=sources
    )
    logger.info(
        "Tracing started (screenshots=%s, snapshots=%s, sources=%s)",
        screenshots,
        snapshots,
        sources,
    )


async def stop_tracing(context: BrowserContext, save_path: str | Path) -> str:
    """Stop tracing and export a .zip trace file. Returns absolute path."""
    out = Path(save_path)
    out.parent.mkdir(parents=True, exist_ok=True)
    await context.tracing.stop(path=str(out))
    logger.info("Tracing saved: %s", out)
    return str(out.resolve())
