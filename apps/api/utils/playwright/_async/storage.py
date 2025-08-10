from __future__ import annotations

from pathlib import Path
from typing import Optional, Dict, Any
from playwright.async_api import Browser, BrowserContext

from utils.logger import setup_logger

logger = setup_logger(__name__)


async def new_context_with_storage(
    browser: Browser,
    storage_state_path: Optional[str | Path] = None,
    **context_kwargs: Dict[str, Any],
) -> BrowserContext:
    """Create a new context, optionally loading a storage state file."""
    if storage_state_path:
        context_kwargs["storage_state"] = str(storage_state_path)
    context = await browser.new_context(**context_kwargs)
    logger.info("Context created (storage_state=%s)", bool(storage_state_path))
    return context


async def save_storage_state(context: BrowserContext, path: str | Path) -> str:
    """Save storage state (cookies/localStorage) to a file; returns absolute path."""
    out = Path(path)
    out.parent.mkdir(parents=True, exist_ok=True)
    await context.storage_state(path=str(out))
    logger.info("Storage state saved: %s", out)
    return str(out.resolve())
