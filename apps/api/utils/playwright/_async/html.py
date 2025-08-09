from playwright.async_api import Page

from utils.logger import setup_logger

logger = setup_logger(__name__)


async def get_html_content(page: Page) -> str:
    """
    Retrieves the HTML content of the current page asynchronously.

    Args:
        page (Page): Playwright Page object.

    Returns:
        str: HTML content as a string.
    """
    try:
        logger.debug("Fetching HTML content from the current page")
        html_content = await page.content()
        logger.debug(f"HTML content length: {len(html_content)} characters")
        return html_content
    except Exception as e:
        logger.error(f"Unexpected error fetching HTML content: {str(e)}")
        raise RuntimeError("Failed to fetch HTML content") from e


async def extract_element_text(page: Page, selector: str) -> str:
    """
    Extracts text from a specific element on the page asynchronously.

    Args:
        page (Page): Playwright Page object.
        selector (str): CSS selector for the target element.

    Returns:
        str: Text content of the element, or an empty string if not found.
    """
    try:
        logger.debug(f"Extracting text from element with selector: {selector}")
        element = await page.query_selector(selector)
        if element:
            text = await element.inner_text()
            logger.debug(f"Extracted text: {text[:100]}...")
            return text
        else:
            logger.warning(f"Element with selector '{selector}' not found on the page")
            return ""
    except Exception as e:
        logger.error(
            f"Unexpected error extracting element text for selector '{selector}': {str(e)}"
        )
        raise RuntimeError(f"Failed to extract text for selector '{selector}'") from e
