from __future__ import annotations

from typing import Dict, Any

from scraping_platform.models.response import ScriptResponseModel, ErrorResponse

# Bridge to legacy helper until migrated
from scrapers.html import scrape_html as legacy_scrape_html


async def scrape_html_service(url: str, clean: bool = False) -> Dict[str, Any]:
    """Wrapper around legacy HTML scraper returning standard dict."""
    result = await legacy_scrape_html(url=url, clean=clean)
    # legacy returns dict already; ensure shape
    if isinstance(result, ScriptResponseModel):
        return result.to_dict()
    return result
