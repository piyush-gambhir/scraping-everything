import os
import pytest

from utils.playwright._async.browser import launch_browser


@pytest.mark.asyncio
@pytest.mark.skipif(
    os.getenv("SKIP_PLAYWRIGHT_TESTS") == "1", reason="Playwright tests skipped"
)
async def test_playwright_launch_and_close():
    browser = playwright = context = page = None
    try:
        browser, playwright, context, page = await launch_browser(
            headless=True, browser_type="chromium", create_context=True
        )
        assert page is not None
    finally:
        try:
            if page:
                await page.close()
            if context:
                await context.close()
            if browser:
                await browser.close()
            if playwright:
                await playwright.stop()
        except Exception:
            pass
