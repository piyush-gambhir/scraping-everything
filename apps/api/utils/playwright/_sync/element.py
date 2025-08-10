from utils.logger import setup_logger

logger = setup_logger(__name__)


def wait_for_element(page, selector, timeout=30000):
    """
    Wait for an element to appear on the page.
    """
    try:
        logger.info("Waiting for element with selector: %s", selector)
        element = page.wait_for_selector(selector, timeout=timeout)
        logger.info("Element found: %s", selector)
        return element
    except Exception as e:
        logger.error("Error: Element %s not found within %d ms", selector, timeout)
        raise e


def extract_text(page, selector):
    """
    Extracts text from a page element using its selector.
    """
    try:
        logger.info("Extracting text from element with selector: %s", selector)
        element = page.query_selector(selector)
        if element:
            text = element.inner_text()
            logger.info("Text extracted: %s", text)
            return text
        else:
            logger.warning("Element not found for selector: %s", selector)
            raise ValueError(f"Element not found for selector: {selector}")
    except Exception as e:
        logger.error("Error extracting text: %s", e)
        return None


def click_element(page, selector):
    """
    Clicks an element using the given selector.
    """
    try:
        logger.info("Clicking element with selector: %s", selector)
        page.click(selector)
        logger.info("Element clicked: %s", selector)
    except Exception as e:
        logger.error("Error clicking element %s: %s", selector, e)
        raise e


def fill_form_field(page, selector, value):
    """
    Fills a form field with the specified value.
    """
    try:
        logger.info("Filling form field with selector: %s", selector)
        page.fill(selector, value)
        logger.info("Form field filled: %s", selector)
    except Exception as e:
        logger.error("Error filling form field %s: %s", selector, e)
        raise e
