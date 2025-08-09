import os
from playwright.sync_api import Page, PlaywrightError

from utils.logger import setup_logger

logger = setup_logger(__name__)

def take_screenshot(page: Page, path: str = "screenshot.png", full_page: bool = True) -> None:
    """
    Takes a screenshot of the page synchronously.

    Args:
        page (Page): The Playwright Page object.
        path (str): The file path to save the screenshot. Defaults to 'screenshot.png'.
        full_page (bool): Whether to capture the full page. Defaults to True.

    Raises:
        RuntimeError: If an error occurs while taking the screenshot.
    """
    try:
        # Normalize the screenshot path
        screenshot_path = os.path.abspath(path)
        logger.info(f"Taking screenshot and saving to {screenshot_path}")
        logger.debug(f"Screenshot options - full_page: {full_page}")

        # Take the screenshot
        page.screenshot(path=screenshot_path, full_page=full_page)
        logger.info(f"Screenshot saved successfully to {screenshot_path}")

    except PlaywrightError as pe:
        logger.error(f"PlaywrightError while taking screenshot: {str(pe)}")
        raise RuntimeError(f"Failed to take screenshot due to PlaywrightError: {str(pe)}") from pe

    except OSError as os_error:
        logger.error(f"OS error while saving screenshot to {screenshot_path}: {str(os_error)}")
        raise RuntimeError(f"Failed to save screenshot to {screenshot_path} due to OS error: {str(os_error)}") from os_error

    except Exception as e:
        logger.error(f"Unexpected error while taking screenshot: {str(e)}")
        raise RuntimeError(f"Failed to take screenshot: {str(e)}") from e
