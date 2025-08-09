from bs4 import BeautifulSoup, Tag, Comment
import re
from typing import List, Optional, Union
import aiofiles
import os

from utils.logger import setup_logger

logger = setup_logger(__name__)


async def save_html_to_file(html: str, file_path: str) -> None:
    try:
        if not html:
            logger.error("HTML content is empty. Cannot save.")
            return

        # Ensure file_path is relative to project root
        if not file_path.startswith("/"):
            file_path = f"./{file_path}"
        else:
            file_path = f".{file_path}"

        directory = os.path.dirname(file_path)
        os.makedirs(directory, exist_ok=True)
        logger.info(f"Ensured directory exists: {directory}")

        async with aiofiles.open(file_path, "w", encoding="utf-8") as f:
            await f.write(html)
        logger.info(f"HTML content successfully saved to {file_path}")
    except Exception as e:
        logger.error(f"Failed to save HTML content to file: {e}")
        raise


def extract_image_urls_from_html(soup: Union[str, BeautifulSoup]) -> List[str]:
    """
    Extracts all image URLs from the provided HTML content using a comprehensive regex pattern.
    This method searches through the entire HTML content as plain text.
    """
    if isinstance(soup, str):
        soup = BeautifulSoup(soup, "html.parser")

    html = str(soup)
    image_url_pattern = re.compile(
        r"https?://[^\s\"'<>]+?\.(?:jpg|jpeg|webp)(?:\?[^\"'\s<>]*)?",
        re.IGNORECASE,
    )

    # Find all matching image URLs
    all_image_urls = re.findall(image_url_pattern, html)

    # Remove duplicates and return the list of unique image URLs
    image_urls = list(set(all_image_urls))
    logger.info(f"Extracted {len(image_urls)} image URLs: {image_urls}")
    return image_urls


def remove_irrelevant_tags(
    soup: Union[str, BeautifulSoup],
    tags_to_remove: Optional[List[str]] = None,
    image_src_pattern: Optional[str] = r"^/static/.*|\.svg$|\.gif$|^data:image/.*|^$",
) -> BeautifulSoup:
    """
    Removes specified irrelevant tags from the HTML.

    Args:
        soup (Union[str, BeautifulSoup]): HTML content to process
        tags_to_remove (Optional[List[str]]): List of tag names to remove. Defaults to a predefined list if None.
        image_src_pattern (Optional[str]): Regex pattern to match image sources for removal.

    Returns:
        BeautifulSoup: The modified BeautifulSoup object with irrelevant tags removed.
    """
    if isinstance(soup, str):
        soup = BeautifulSoup(soup, "html.parser")

    if tags_to_remove is None:
        tags_to_remove = [
            "script",
            "style",
            "nav",
            "footer",
            "header",
            "aside",
            "form",
            "button",
            "input",
            "select",
            "textarea",
            "figure",
            "svg",
            "path",
            "g",
            "defs",
            "clipPath",
            "meta",
            "link",
            "title",
            "noscript",
            "font",
            "a",
            "hr",
            "param",  # Parameters for embedded objects
            "base",  # Base URL elements
            "ins",  # Typically used for ads or sponsored content
            "del",  # Strikethrough text (often irrelevant)
            "br",
            "img",
        ]

    if image_src_pattern:
        try:
            img_pattern = re.compile(image_src_pattern)
            for img in soup.find_all("img", src=img_pattern):
                img.decompose()
        except re.error as e:
            logger.error(
                f"Invalid image source regex pattern: {image_src_pattern}. Error: {e}"
            )

    logger.info("Starting to remove irrelevant tags")

    for tag in tags_to_remove:
        elements = soup.find_all(tag)
        for element in elements:
            element.decompose()

    logger.info("Successfully removed irrelevant tags")
    return soup


def remove_empty_tags(
    soup: Union[str, BeautifulSoup],
    self_closing_tags: list = ["br", "hr", "img", "input", "meta", "link"],
    exempt_tags: list = ["iframe", "script", "style"],
) -> BeautifulSoup:
    """
    Recursively removes empty tags from the HTML.
    A tag is considered empty if it has no meaningful text and no child tags.
    Certain tags can be exempted from removal regardless of their content.
    """
    if isinstance(soup, str):
        soup = BeautifulSoup(soup, "html.parser")

    while True:
        # Find all tags that are not self-closing, not exempt, have no text, and have no child tags
        empty_tags = soup.find_all(
            lambda tag: (
                isinstance(tag, Tag)
                and tag.name not in self_closing_tags
                and tag.name not in exempt_tags
                and not tag.get_text(strip=True)
                # No child tags at all
                and not tag.find_all(True, recursive=False)
            )
        )

        # Find <img> tags without 'src' and <a> tags without 'href'
        img_a_tags_to_remove = soup.find_all(
            lambda tag: (
                (
                    tag.name == "img"
                    and (
                        not tag.has_attr("src")
                        or tag.has_attr("src")
                        and tag["src"] == ""
                    )
                )
                or (tag.name == "a" and not tag.has_attr("href"))
            )
        )

        if not empty_tags and not img_a_tags_to_remove:
            break

        for tag in empty_tags:
            tag.decompose()

        for tag in img_a_tags_to_remove:
            tag.decompose()

    logger.info(
        "Successfully removed empty tags and specified tags without required attributes"
    )
    return soup


def remove_html_comments(soup: Union[str, BeautifulSoup]) -> BeautifulSoup:
    """
    Removes HTML comments from the HTML.
    """
    if isinstance(soup, str):
        soup = BeautifulSoup(soup, "html.parser")

    logger.info("Removing HTML comments")
    comments = soup.find_all(string=lambda text: isinstance(text, Comment))
    for comment in comments:
        comment.extract()
    logger.info("Successfully removed HTML comments")
    return soup


def remove_hidden_elements(soup: Union[str, BeautifulSoup]) -> BeautifulSoup:
    """
    Removes elements that are hidden via inline styles.
    """
    if isinstance(soup, str):
        soup = BeautifulSoup(soup, "html.parser")

    logger.info("Removing hidden elements")
    hidden_elements = soup.find_all(
        style=lambda value: value and "display:none" in value.replace(" ", "").lower()
    )
    for element in hidden_elements:
        element.decompose()
    logger.info("Successfully removed hidden elements")
    return soup


def remove_inline_styles_and_scripts(soup: Union[str, BeautifulSoup]) -> BeautifulSoup:
    """
    Removes inline styles and script attributes from all tags.
    """
    if isinstance(soup, str):
        soup = BeautifulSoup(soup, "html.parser")

    logger.info("Removing inline styles and script attributes")
    for tag in soup.find_all(True):
        if tag.has_attr("style"):
            del tag["style"]
        # Remove other unwanted attributes if necessary
        # Example: Remove 'onclick', 'onmouseover', etc.
        for attr in list(tag.attrs):
            if attr.startswith("on"):
                del tag[attr]
    logger.info("Successfully removed inline styles and script attributes")
    return soup


def normalize_whitespace(soup: Union[str, BeautifulSoup]) -> BeautifulSoup:
    """
    Normalizes whitespace in the text nodes of the HTML.
    """
    if isinstance(soup, str):
        soup = BeautifulSoup(soup, "html.parser")

    logger.info("Normalizing whitespace")
    for element in soup.find_all(text=True):
        if isinstance(element, Comment):
            continue
        cleaned_text = re.sub(r"\s+", " ", element.string).strip()
        element.replace_with(cleaned_text)
    logger.info("Successfully normalized whitespace")
    return soup


def remove_duplicate_attributes(soup: Union[str, BeautifulSoup]) -> BeautifulSoup:
    """
    Removes duplicate attributes from all tags.
    """
    if isinstance(soup, str):
        soup = BeautifulSoup(soup, "html.parser")

    logger.info("Removing duplicate attributes")
    for tag in soup.find_all(True):
        seen = {}
        attrs = tag.attrs
        for attr, value in list(attrs.items()):
            if attr in seen:
                del tag.attrs[attr]
            else:
                seen[attr] = value
    logger.info("Successfully removed duplicate attributes")
    return soup


def remove_irrelevant_attributes(
    soup: Union[str, BeautifulSoup],
    relevant_attributes: list | None = ["src"],
) -> BeautifulSoup:
    """
    Removes all attributes from tags except those specified in relevant_attributes.

    Args:
        soup (Union[str, BeautifulSoup]): HTML content to process
        relevant_attributes (list): List of attribute names to keep

    Returns:
        BeautifulSoup: The processed BeautifulSoup object
    """
    if isinstance(soup, str):
        soup = BeautifulSoup(soup, "html.parser")

    logger.info("Removing irrelevant attributes from tags")

    for tag in soup.find_all(True):
        # Get list of current attributes
        attrs = list(tag.attrs.keys())

        # Remove all attributes not in relevant_attributes
        for attr in attrs:
            if attr not in relevant_attributes:
                del tag[attr]

    logger.info("Successfully removed irrelevant attributes")
    return soup
