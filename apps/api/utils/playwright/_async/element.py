from __future__ import annotations

from typing import Optional
from playwright.async_api import Page

from utils.logger import setup_logger

logger = setup_logger(__name__)


async def wait_visible(
    page: Page, selector: str, timeout: Optional[int] = None
) -> None:
    """Wait until element is visible using locator API (auto-wait).

    This follows Playwright's best practices to rely on auto-waiting and locators.
    See: https://playwright.dev/docs/intro
    """
    await page.locator(selector).wait_for(state="visible", timeout=timeout)


async def safe_click(
    page: Page,
    selector: str,
    timeout: Optional[int] = None,
    trial: bool = False,
) -> None:
    """Click an element with auto-wait, visibility, and optional trial mode."""
    locator = page.locator(selector)
    await locator.wait_for(state="visible", timeout=timeout)
    await locator.click(timeout=timeout, trial=trial)


async def fill_field(
    page: Page,
    selector: str,
    value: str,
    clear: bool = True,
    timeout: Optional[int] = None,
) -> None:
    """Fill a field; optionally clear first (uses locator API)."""
    locator = page.locator(selector)
    await locator.wait_for(state="visible", timeout=timeout)
    if clear:
        await locator.fill("", timeout=timeout)
    await locator.fill(value, timeout=timeout)


async def get_text(page: Page, selector: str, timeout: Optional[int] = None) -> str:
    """Get inner text safely using locators with visibility wait."""
    locator = page.locator(selector)
    await locator.wait_for(state="visible", timeout=timeout)
    return await locator.inner_text()


from utils.logger import setup_logger

logger = setup_logger(__name__)


def wait_for_element(page, selector, timeout=30000):
    """
    Wait for an element to appear on the page.
    """
    try:
        logger.info(f"Waiting for element with selector: {selector}")
        element = page.wait_for_selector(selector, timeout=timeout)
        logger.info(f"Element found: {selector}")
        return element
    except Exception as e:
        logger.error(f"Error: Element {selector} not found within {timeout} ms")
        raise e


def extract_text(page, selector):
    """
    Extracts text from a page element using its selector.
    """
    try:
        logger.info(f"Extracting text from element with selector: {selector}")
        element = page.query_selector(selector)
        if element:
            text = element.inner_text()
            logger.info(f"Text extracted: {text}")
            return text
        else:
            logger.warning(f"Element not found for selector: {selector}")
            raise ValueError(f"Element not found for selector: {selector}")
    except Exception as e:
        logger.error(f"Error extracting text: {e}")
        return None


def click_element(page, selector):
    """
    Clicks an element using the given selector.
    """
    try:
        logger.info(f"Clicking element with selector: {selector}")
        page.click(selector)
        logger.info(f"Element clicked: {selector}")
    except Exception as e:
        logger.error(f"Error clicking element {selector}: {e}")
        raise e


def fill_form_field(page, selector, value):
    """
    Fills a form field with the specified value.
    """
    try:
        logger.info(f"Filling form field with selector: {selector}")
        page.fill(selector, value)
        logger.info(f"Form field filled: {selector}")
    except Exception as e:
        logger.error(f"Error filling form field {selector}: {e}")
        raise e
