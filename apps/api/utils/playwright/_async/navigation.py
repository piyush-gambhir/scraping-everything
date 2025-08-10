from playwright.async_api import Page, TimeoutError
from utils.logger import setup_logger

logger = setup_logger(__name__)


async def navigate_to_url(
    page: Page,
    url: str,
    wait_until: str = "networkidle",
    timeout: int = 60000,
    headers: dict | None = None,
) -> bool:
    """
    Navigates the provided Page instance to the specified URL asynchronously with enhanced error handling.

    Args:
        page (Page): The Playwright Page instance to use.
        url (str): The URL to navigate to.
        wait_until (str): The condition to wait for. Defaults to "networkidle".
        timeout (int): The maximum time to wait for navigation, in milliseconds. Defaults to 60 seconds.

    Returns:
        bool: True if navigation was successful, False otherwise.
    """
    try:
        logger.info("Navigating to URL: %s...", url[:100])
        if headers:
            await page.set_extra_http_headers(headers)

        # Attach event listeners for debugging
        # page.on('request', lambda request: logger.debug(f'>> {request.method} {request.url}'))
        # page.on('response', lambda response: logger.debug(f'<< {response.status} {response.url}'))
        # page.on('console', lambda msg: logger.info(f'CONSOLE: {msg.text}'))
        # page.on('pageerror', lambda err: logger.error(f'PAGE ERROR: {err}'))

        # Navigate to the URL
        await page.goto(url, timeout=timeout, wait_until=wait_until)
        logger.info("Successfully navigated to %s", url)
        return True
    except TimeoutError as te:
        logger.error("TimeoutError while navigating to URL: %s. Error: %s", url, te)
        return False
    except Exception as e:
        logger.error("Unexpected error navigating to URL: %s. Error: %s", url, e)
        return False
