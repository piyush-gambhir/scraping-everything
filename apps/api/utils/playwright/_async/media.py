import os
from playwright.async_api import Error as PlaywrightError, Page

from utils.logger import setup_logger

logger = setup_logger(__name__)


async def take_screenshot(
    page: Page, path: str = "/data/screenshot.png", full_page: bool = True
) -> None:
    """
    Takes a screenshot of the page asynchronously.

    Args:
        page (Page): The Playwright Page object.
        path (str): The file path to save the screenshot. Defaults to 'screenshot.png'.
        full_page (bool): Whether to capture the full page. Defaults to True.

    Raises:
        RuntimeError: If an error occurs while taking the screenshot.
    """
    try:
        screenshot_path = os.path.abspath(path)
        logger.info("Taking screenshot and saving to %s", screenshot_path)
        logger.debug("Screenshot options - full_page: %s", full_page)

        await page.screenshot(path=screenshot_path, full_page=full_page)
        logger.info("Screenshot saved successfully to %s", screenshot_path)

    except PlaywrightError as pe:
        logger.error("PlaywrightError while taking screenshot: %s", pe)
        raise RuntimeError(
            f"Failed to take screenshot due to PlaywrightError: {str(pe)}"
        ) from pe

    except OSError as os_error:
        logger.error(
            "OS error while saving screenshot to %s: %s", screenshot_path, os_error
        )
        raise RuntimeError(
            f"Failed to save screenshot to {screenshot_path} due to OS error: {str(os_error)}"
        ) from os_error

    except Exception as e:
        logger.error("Unexpected error while taking screenshot: %s", e)
        raise RuntimeError(f"Failed to take screenshot: {str(e)}") from e
