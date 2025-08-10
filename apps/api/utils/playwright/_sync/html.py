from playwright.sync_api import Page

from utils.logger import setup_logger

logger = setup_logger(__name__)


def get_html_content(page: Page) -> str:
    """
    Retrieves the HTML content of the current page.
    :param page: Playwright Page object
    :return: HTML content as a string
    """
    try:
        logger.info("Fetching HTML content from the current page")
        html_content = page.content()
        logger.info("Successfully retrieved HTML content")
        return html_content
    except Exception as e:
        logger.error("Error fetching HTML content: %s", e)
        raise


def save_html_to_file(html_content: str, file_path: str) -> None:
    """
    Saves the HTML content to a file.
    :param html_content: HTML content as a string
    :param file_path: Path to save the HTML file
    """
    try:
        logger.info("Saving HTML content to file: %s", file_path)
        with open(file_path, "w", encoding="utf-8") as f:
            f.write(html_content)
        logger.info("HTML content successfully saved to %s", file_path)
    except Exception as e:
        logger.error("Error saving HTML content to file: %s", e)
        raise


def extract_element_text(page: Page, selector: str) -> str:
    """
    Extracts text from a specific element on the page.
    :param page: Playwright Page object
    :param selector: CSS selector for the target element
    :return: Text content of the element
    """
    try:
        logger.info("Extracting text from element with selector: %s", selector)
        element = page.query_selector(selector)
        if element:
            text = element.inner_text()
            logger.info("Successfully extracted text: %s", text)
            return text
        else:
            logger.warning("Element with selector %s not found", selector)
            return ""
    except Exception as e:
        logger.error("Error extracting element text: %s", e)
        raise
