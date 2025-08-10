from playwright.sync_api import sync_playwright
import time

from utils.logger import setup_logger

logger = setup_logger(__name__)


def launch_browser(
    headless: bool = True,
    browser_type: str = "chromium",
    args: list | None = None,
    create_context: bool = False,
):
    """
    Launches the browser using Playwright synchronously.

    :param headless: Whether to run the browser in headless mode.
    :param browser_type: Browser type, e.g., 'chromium', 'firefox', or 'webkit'.
    :param args: Additional launch arguments for the browser.
    :param create_context: If True, creates a new browser context and page.
    :return: Tuple of (browser, playwright, context, page) if create_context is True,
             otherwise (browser, playwright).
    """

    start_time = time.time()
    logger.info(
        "Launching %s browser synchronously (headless: %s)", browser_type, headless
    )

    # Start Playwright
    playwright = sync_playwright().start()
    try:
        # Select the browser type
        launch_args = args or ["--no-sandbox", "--disable-gpu"]
        if browser_type == "chromium":
            browser = playwright.chromium.launch(headless=headless, args=launch_args)
            logger.info("Chromium browser launched successfully")
        elif browser_type == "firefox":
            browser = playwright.firefox.launch(headless=headless, args=launch_args)
            logger.info("Firefox browser launched successfully")
        elif browser_type == "webkit":
            browser = playwright.webkit.launch(headless=headless, args=launch_args)
            logger.info("Webkit browser launched successfully")
        else:
            logger.error("Invalid browser type: %s", browser_type)
            raise ValueError(
                "Invalid browser type. Choose 'chromium', 'firefox', or 'webkit'."
            )

        elapsed_time = time.time() - start_time  # Calculate elapsed time
        logger.info("Browser launched in %.2f seconds", elapsed_time)

        # Optionally create a context and page
        if create_context:
            context = browser.new_context()
            page = context.new_page()
            logger.info("Browser context and page created successfully")
            return browser, playwright, context, page

        return browser, playwright
    except Exception as e:
        logger.error("Error launching browser synchronously: %s", e)
        playwright.stop()
        raise
