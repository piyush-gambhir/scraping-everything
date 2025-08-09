from playwright.async_api import async_playwright
import time

from utils.logger import setup_logger

logger = setup_logger(__name__)


async def launch_browser(
    headless: bool = True,
    browser_type: str = "firefox",
    args: list = ["--no-sandbox", "--disable-gpu"],
    create_context: bool = False,
    proxy: dict = None,
):
    """
    Launches the browser using Playwright asynchronously.

    :param headless: Whether to run the browser in headless mode.
    :param browser_type: Browser type, e.g., 'chromium', 'firefox', or 'webkit'.
    :param args: Additional launch arguments for the browser.
    :param create_context: If True, creates a new browser context and page.
    :return: Tuple of (browser, playwright, context, page) if create_context is True,
             otherwise (browser, playwright).
    """

    start_time = time.time()
    logger.debug(
        f"Launching {browser_type} browser asynchronously (headless: {headless})"
    )

    playwright = await async_playwright().start()
    try:
        if browser_type == "chromium":
            browser = await playwright.chromium.launch(
                headless=headless, args=args, proxy=proxy
            )
            logger.debug("Chromium browser launched successfully")
        elif browser_type == "firefox":
            browser = await playwright.firefox.launch(
                headless=headless, args=args, proxy=proxy
            )
            logger.debug("Firefox browser launched successfully")
        elif browser_type == "webkit":
            browser = await playwright.webkit.launch(
                headless=headless, args=args, proxy=proxy
            )
            logger.debug("Webkit browser launched successfully")
        else:
            logger.error(f"Invalid browser type: {browser_type}")
            raise ValueError(
                "Invalid browser type. Choose 'chromium', 'firefox', or 'webkit'."
            )

        elapsed_time = time.time() - start_time
        logger.debug(f"Browser launched in {elapsed_time:.2f} seconds")

        if create_context:
            context = await browser.new_context()
            page = await context.new_page()
            logger.debug("Browser context and page created successfully")
            return browser, playwright, context, page

        return browser, playwright
    except Exception as e:
        logger.error(f"Error launching browser asynchronously: {str(e)}")
        await playwright.stop()
        raise
