from playwright.sync_api import sync_playwright
import time

from utils.logger import setup_logger

logger = setup_logger(__name__)


def launch_browser(
    headless=True,
    browser_type="firefox",
    args=["--no-sandbox", "--disable-gpu"],
    create_context=False,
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
        f"Launching {browser_type} browser synchronously (headless: {headless})"
    )

    # Start Playwright
    playwright = sync_playwright().start()
    try:
        # Select the browser type
        if browser_type == "chromium":
            browser = playwright.chromium.launch(headless=headless, args=args)
            logger.info("Chromium browser launched successfully")
        elif browser_type == "firefox":
            browser = playwright.firefox.launch(headless=headless, args=args)
            logger.info("Firefox browser launched successfully")
        elif browser_type == "webkit":
            browser = playwright.webkit.launch(headless=headless, args=args)
            logger.info("Webkit browser launched successfully")
        else:
            logger.error(f"Invalid browser type: {browser_type}")
            raise ValueError(
                "Invalid browser type. Choose 'chromium', 'firefox', or 'webkit'."
            )

        elapsed_time = time.time() - start_time  # Calculate elapsed time
        logger.info(
            f"Browser launched in {elapsed_time:.2f} seconds"
        )  # Log the time taken

        # Optionally create a context and page
        if create_context:
            context = browser.new_context()
            page = context.new_page()
            logger.info("Browser context and page created successfully")
            return browser, playwright, context, page

        return browser, playwright
    except Exception as e:
        logger.error(f"Error launching browser synchronously: {str(e)}")
        playwright.stop()
        raise
