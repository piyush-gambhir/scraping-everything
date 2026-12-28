import time
import asyncio
from typing import Optional, Dict, Any, List
from urllib.parse import unquote, urlsplit

from playwright.async_api import Page
import structlog

from utils.playwright._async.shared_browser import SharedBrowser
from .base_scraper import BaseScraper, BrowserConfig, ScrapingResult, ScrapingMode

logger = structlog.get_logger()


def _proxy(url: str) -> Dict[str, str]:
    """Playwright proxy settings. Chromium ignores credentials inside the address."""
    if "://" not in url:
        url = f"http://{url}"
    parts = urlsplit(url)
    if parts.username is None:
        return {"server": url}
    return {
        "server": f"{parts.scheme}://{parts.netloc.rpartition('@')[2]}",
        "username": unquote(parts.username),
        "password": unquote(parts.password or ""),
    }


class PlaywrightScraper(BaseScraper):
    """Scrapes with the settings of one request.

    The browser can be shared with other scrapers. Every page gets its own context, so
    cookies, headers, storage and proxy never reach another request.
    """

    def __init__(self, config: BrowserConfig, browser: Optional[SharedBrowser] = None):
        super().__init__(config)
        self._owns_browser = browser is None
        self.browser = browser or SharedBrowser(headless=config.headless)

    def _context_options(self) -> Dict[str, Any]:
        options: Dict[str, Any] = {
            "viewport": {
                "width": self.config.viewport_width,
                "height": self.config.viewport_height,
            },
            "extra_http_headers": self.config.extra_headers,
        }
        if self.config.user_agent:
            options["user_agent"] = self.config.user_agent
        if self.config.device == "mobile":
            options["viewport"] = {"width": 390, "height": 844}
            options["is_mobile"] = True
            options["device_scale_factor"] = 2
        if self.config.proxy_url:
            options["proxy"] = _proxy(self.config.proxy_url)
        if self.config.cookies:
            options["cookies"] = self.config.cookies
        return options

    def _page(self, extra_seconds: float = 0):
        # Every step has its own limit, except reading the page: a script that never
        # ends blocks that for good. So this only has to be longer than all steps.
        limit = self.config.timeout + self.config.wait_for_timeout / 1000 + 60
        return self.browser.page(self._context_options(), limit + extra_seconds)

    def _extra_seconds(self, mode: ScrapingMode, options: Dict[str, Any]) -> float:
        """The longest time the optional steps of a scrape can take"""
        if mode == ScrapingMode.STATIC:
            return 0
        interactive = mode == ScrapingMode.INTERACTIVE
        seconds = 200 if options.get("close_modals", interactive) else 0
        if options.get("infinite_scroll"):
            seconds += 10 * options.get("scroll_limit", 5)
        if interactive:
            seconds += 35 * len(options.get("dropdown_selectors") or [])
            if options.get("handle_pagination"):
                seconds += (seconds + self.config.wait_for_timeout / 1000 + 65) * (options.get("max_pages", 3) - 1)
        return seconds

    async def scrape(
        self, url: str, mode: ScrapingMode = ScrapingMode.DYNAMIC, **kwargs
    ) -> ScrapingResult:
        """Scrape content from URL using Playwright"""
        start_time = time.time()

        try:
            async with self._page(self._extra_seconds(mode, kwargs)) as page:
                response = await page.goto(url, timeout=self.config.timeout * 1000)

                if not response:
                    raise Exception("Failed to load page - no response")

                status_code = response.status

                if mode == ScrapingMode.STATIC:
                    content = await page.content()
                elif mode == ScrapingMode.DYNAMIC:
                    content = await self._scrape_dynamic(page, kwargs)
                else:
                    metadata, cleaned_content = await self._scrape_interactive(page, kwargs)

            # Parsing a big page takes seconds of CPU: keep it off the event loop.
            if mode != ScrapingMode.INTERACTIVE:
                metadata, cleaned_content = await asyncio.to_thread(
                    self._process_content, content, url
                )

            load_time = time.time() - start_time

            return ScrapingResult(
                url=url,
                content=cleaned_content,
                metadata=metadata,
                success=True,
                load_time=load_time,
                content_length=len(cleaned_content),
                status_code=status_code,
            )

        except Exception as e:
            load_time = time.time() - start_time
            logger.error("Scraping failed", url=url, error=str(e))

            return ScrapingResult(
                url=url,
                content="",
                metadata={},
                success=False,
                error_message=str(e),
                load_time=load_time,
                content_length=0,
            )

    async def _scrape_dynamic(self, page: Page, options: Dict[str, Any]) -> str:
        await self._prepare_page(page, options)
        return await page.content()

    async def _prepare_page(self, page: Page, options: Dict[str, Any]) -> None:

        if self.config.wait_for_selector:
            try:
                await page.wait_for_selector(
                    self.config.wait_for_selector, timeout=self.config.wait_for_timeout
                )
            except Exception as e:
                logger.warning(
                    "Wait for selector failed",
                    selector=self.config.wait_for_selector,
                    error=str(e),
                )

        try:
            await page.wait_for_load_state("networkidle", timeout=10000)
        except Exception as e:
            logger.warning("Network idle wait failed", error=str(e))

        await asyncio.sleep(2)

        if options.get("close_modals"):
            await self._close_modals(page)

        if options.get("infinite_scroll", False):
            await self._handle_infinite_scroll(page, options.get("scroll_limit", 5))

    async def _scrape_interactive(
        self, page: Page, options: Dict[str, Any]
    ) -> tuple[Dict[str, Any], str]:
        """Keep every page's text, even when navigating replaces the document."""
        options = {"close_modals": True, **options}
        limit = options.get("max_pages", 3) if options.get("handle_pagination") else 1
        metadata = {}
        pages = []
        for index in range(limit):
            await self._prepare_page(page, options)
            for selector in options.get("dropdown_selectors") or []:
                try:
                    await page.click(selector)
                    await asyncio.sleep(1)
                except Exception as e:
                    logger.warning("Failed to click dropdown", selector=selector, error=str(e))

            info, text = await asyncio.to_thread(self._process_content, await page.content(), page.url)
            if index == 0:
                metadata = info
            else:
                for key in ("images", "links", "schema_org"):
                    metadata.setdefault(key, []).extend(info.get(key, []))
            pages.append(text)
            if index + 1 == limit or not await self._next_page(page):
                break

        return metadata, "\n\n".join(pages)

    async def _handle_infinite_scroll(self, page: Page, scroll_limit: int):
        """Handle infinite scroll pages"""
        scroll_count = 0

        while scroll_count < scroll_limit:
            previous_height = await page.evaluate("document.body.scrollHeight")

            await page.evaluate("window.scrollTo(0, document.body.scrollHeight)")

            try:
                await page.wait_for_function(
                    f"document.body.scrollHeight > {previous_height}", timeout=5000
                )
            except Exception:
                break

            scroll_count += 1
            await asyncio.sleep(1)

    async def _next_page(self, page: Page) -> bool:
        for selector in (
            'a[aria-label="Next"]',
            'a:has-text("Next")',
            ".pagination .next",
            '[data-testid="pagination-next"]',
            'button:has-text("Next")',
        ):
            try:
                await page.click(selector, timeout=2000)
                return True
            except Exception:
                continue
        return False

    async def _close_modals(self, page: Page):
        """Close common modal dialogs"""
        modal_close_selectors = [
            '[aria-label="Close"]',
            ".modal .close",
            ".popup .close",
            '[data-dismiss="modal"]',
            'button:has-text("Close")',
            'button:has-text("×")',
        ]

        for selector in modal_close_selectors:
            try:
                if await page.is_visible(selector):
                    await page.click(selector)
                    await asyncio.sleep(0.5)
            except Exception:
                continue

    async def screenshot(
        self, url: str, output_path: str, full_page: bool = True
    ) -> bool:
        """Take screenshot of the page"""
        try:
            async with self._page() as page:
                await page.goto(url, timeout=self.config.timeout * 1000)

                await page.wait_for_load_state("networkidle", timeout=10000)

                await page.screenshot(path=output_path, full_page=full_page)
            return True

        except Exception as e:
            logger.error("Screenshot failed", url=url, error=str(e))
            return False

    async def extract_links(self, url: str) -> List[Dict[str, str]]:
        """Extract all links from the page"""
        try:
            async with self._page() as page:
                await page.goto(url, timeout=self.config.timeout * 1000)

                return await page.evaluate("""
                    () => {
                        const links = Array.from(document.querySelectorAll('a[href]'));
                        return links.map(link => ({
                            href: link.href,
                            text: link.textContent.trim(),
                            title: link.title || ''
                        }));
                    }
                """)

        except Exception as e:
            logger.error("Link extraction failed", url=url, error=str(e))
            return []

    async def cleanup(self):
        """Close the browser, unless it is shared with other scrapers"""
        if self._owns_browser:
            await self.browser.close()
