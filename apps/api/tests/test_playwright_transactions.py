import asyncio
import json
from unittest.mock import AsyncMock, Mock

import pytest

from utils.playwright.AsyncPlaywrightManager import BrowserConfig, PlaywrightUtils


@pytest.mark.asyncio
async def test_same_url_responses_follow_requests_even_out_of_order(tmp_path):
    manager = PlaywrightUtils(BrowserConfig(temp_dir=str(tmp_path)))
    handlers = {}
    manager.page = Mock()
    manager.page.on.side_effect = handlers.__setitem__
    manager._setup_network_monitoring()
    url = "https://example.org/api"
    responses = []
    for index in ("first", "second"):
        request = Mock(url=url, method="POST", headers={}, post_data=index, resource_type="xhr")
        await handlers["request"](request)
        responses.append(Mock(
            url=url, request=request, status=200, headers={},
            text=AsyncMock(return_value=index * 500),
        ))
    await asyncio.gather(*(handlers["response"](r) for r in reversed(responses)))
    path = tmp_path / "both.json"
    await manager.save_network_data(str(path), format="both")
    data = json.loads(path.read_text())
    assert data["summary"]["completed_transactions"] == 2
    assert len(data["requests"]) == len(data["responses"]) == 2
    for item in data["transactions"]:
        assert item["response"]["body"] == (item["request"]["post_data"] * 500)[:1000]


@pytest.mark.asyncio
async def test_pagination_keeps_each_page_once(monkeypatch):
    from scrapers.playwright_scraper import BrowserConfig, PlaywrightScraper

    scraper = PlaywrightScraper(BrowserConfig())
    page = Mock(url="https://example.org")
    page.content = AsyncMock(side_effect=["<main>One</main>", "<main>Two</main>"])
    page.click = AsyncMock()
    monkeypatch.setattr(scraper, "_prepare_page", AsyncMock())
    _, text = await scraper._scrape_interactive(
        page, {"handle_pagination": True, "max_pages": 2}
    )
    assert text == "One\n\nTwo"
    page.click.assert_awaited_once()
