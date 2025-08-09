from bs4 import BeautifulSoup
from lxml import etree
from collections import deque
from urllib.parse import urlparse
import re
import requests

import xml.etree.ElementTree as ET

from utils.url import parse_url
from utils.logger import setup_logger
from utils.playwright._sync.navigation import navigate_to_url

logger = setup_logger(__name__)

EXCLUDED_DOMAINS = {
    "sitemaps.org",
    "facebook.com",
    "youtube.com",
    "wordpress.org",
    "google.com",
    "google.ca",
    "google.com.au",
    "google.co.uk",
}


def is_excluded(url, excluded_domains):
    """
    Determines if the given URL belongs to an excluded domain.

    Args:
        url (str): The URL to check.
        excluded_domains (set): A set of domains to exclude.

    Returns:
        bool: True if the URL's domain is in excluded_domains, False otherwise.
    """
    try:
        parsed_url = urlparse(url)
        domain = parsed_url.hostname or ""
        domain = domain.lower()
        return any(
            domain == excluded_domain or domain.endswith(f".{excluded_domain}")
            for excluded_domain in excluded_domains
        )
    except Exception as e:
        logger.error(f"Error parsing URL for exclusion: {url}, error: {e}")
        return False


def fetch_sitemap_urls_playwright(browser, sitemap_url, visited=None, max_depth=10):
    """
    Extracts all URLs from a given sitemap URL using Playwright, including nested sitemaps.
    Implements visited tracking and maximum recursion depth to prevent infinite loops.

    Args:
        browser: Playwright browser instance.
        sitemap_url (str): The URL of the sitemap to parse.
        visited (set, optional): Set of already visited sitemap URLs. Defaults to None.
        max_depth (int, optional): Maximum depth for nested sitemaps. Defaults to 10.

    Returns:
        tuple: (
            sitemap_accessibility (bool),
            sitemap_accessibility_message (str),
            sitemap_urls (list),
            sitemap_types (str)
        )
    """
    if visited is None:
        visited = set()
    sitemap_urls = set()  # Use set to avoid duplicates
    sitemap_types_found = set()
    sitemap_accessibility = False
    sitemap_accessibility_message = ""

    # Initialize a queue with the initial sitemap URL and its depth
    queue = deque()
    queue.append((sitemap_url, 0))

    try:
        while queue:
            current_sitemap, depth = queue.popleft()
            current_sitemap_lower = current_sitemap.lower()

            # Skip sitemaps containing excluded domains
            if is_excluded(current_sitemap_lower, EXCLUDED_DOMAINS):
                logger.debug(f"Skipping excluded sitemap domain: {current_sitemap}")
                continue

            if current_sitemap in visited:
                logger.debug(f"Already visited sitemap: {current_sitemap}. Skipping.")
                continue
            if depth > max_depth:
                logger.warning(
                    f"Maximum sitemap nesting depth reached at: {current_sitemap}. Skipping further nesting."
                )
                continue

            visited.add(current_sitemap)
            logger.info(
                f"Fetching sitemap using Playwright from URL: {current_sitemap} at depth {depth}"
            )

            context = None
            page = None
            try:
                browser_context = browser.new_context()
                page = browser_context.new_page()
                navigate_to_url(page, current_sitemap)
                sitemap_content = page.content()
                if not sitemap_content:
                    logger.warning(f"Failed to fetch sitemap: HTTP {page.status}")
                    sitemap_accessibility_message += f"Failed to fetch sitemap {current_sitemap}: HTTP {page.status}\n"
                    continue
            except Exception as fetch_error:
                logger.error(
                    f"Error fetching sitemap {current_sitemap}: {str(fetch_error)}"
                )
                sitemap_accessibility_message += (
                    f"Error fetching sitemap {current_sitemap}: {str(fetch_error)}\n"
                )
                continue
            finally:
                if page:
                    page.close()
                if context:
                    context.close()
            sitemap_accessibility = True
            sitemap_accessibility_message += (
                f"Sitemap accessed successfully: {current_sitemap}\n"
            )
            sitemap_type = identify_sitemap_type(sitemap_content)
            sitemap_types_found.add(sitemap_type)

            logger.debug(f"Sitemap type identified as: {sitemap_type}")

            # Extract URLs based on sitemap type
            extracted_urls = []
            try:
                if sitemap_type in ["XML", "Sitemap Index"]:
                    # Parse XML with lxml for better namespace support
                    parser = etree.XMLParser(recover=True)
                    root = etree.fromstring(
                        sitemap_content.encode("utf-8"), parser=parser
                    )
                    namespaces = root.nsmap

                    # Handle default namespace
                    if None in namespaces:
                        namespaces["default"] = namespaces.pop(None)

                    loc_elements = root.xpath("//default:loc", namespaces=namespaces)
                    extracted_urls = [
                        loc.text.strip() for loc in loc_elements if loc.text
                    ]

                elif sitemap_type in ["HTML", "Unknown"]:
                    soup = BeautifulSoup(sitemap_content, "html.parser")
                    extracted_urls = [
                        link["href"].strip()
                        for link in soup.find_all("a", href=True)
                        if link["href"].startswith("http")
                    ]

                elif sitemap_type == "Text":
                    extracted_urls = [
                        line.strip()
                        for line in sitemap_content.split("\n")
                        if line.strip().startswith("http")
                    ]

                logger.debug(
                    f"Found {len(extracted_urls)} URLs in {sitemap_type} sitemap: {current_sitemap}"
                )

            except (etree.XMLSyntaxError, Exception) as parse_error:
                logger.error(
                    f"{sitemap_type} parsing error for sitemap {current_sitemap}: {str(parse_error)}"
                )
                sitemap_accessibility_message += f"{sitemap_type} parsing error for sitemap {current_sitemap}: {str(parse_error)}\n"
                continue

            # Process extracted URLs
            for url in extracted_urls:
                url_lower = url.lower()
                if is_excluded(url_lower, EXCLUDED_DOMAINS):
                    continue

                # Check if URL is another sitemap
                is_sitemap = re.search(r"(sitemap.*\.xml(\.gz)?$)|(\.xml$)", url_lower)
                if is_sitemap:
                    queue.append((url, depth + 1))
                else:
                    sitemap_urls.add(url)

        sitemap_accessibility_message += f"Finished processing sitemap: {sitemap_url}\n"

    except Exception as e:
        sitemap_accessibility_message += (
            f"Error fetching sitemap with Playwright: {str(e)}\n"
        )
        logger.error(f"Error fetching sitemap with Playwright: {str(e)}")

    logger.info(f"Extracted {len(sitemap_urls)} URLs from sitemap(s): {sitemap_url}")
    return (
        sitemap_accessibility,
        sitemap_accessibility_message,
        list(sitemap_urls),  # Convert set to list before returning
        ", ".join(sitemap_types_found),
    )


def fetch_sitemap_urls_requests(sitemap_url):
    """
    Fetches all URLs from a given sitemap URL using requests based on its type.
    """

    def fetch_xml_sitemap_urls_requests(content):
        soup = BeautifulSoup(content, "xml")
        urls = []
        for loc in soup.find_all("loc"):
            url = loc.text.strip()
            if url.endswith(".xml"):
                logger.debug(f"Found nested sitemap: {url}")
                urls.extend(fetch_sitemap_urls_requests(url))
            else:
                urls.append(url)
        return urls

    def fetch_html_sitemap_urls_requests(content):
        soup = BeautifulSoup(content, "html.parser")
        return [
            a["href"]
            for a in soup.find_all("a", href=True)
            if a["href"].startswith("http")
        ]

    def fetch_text_sitemap_urls_requests(content):
        return [
            line.strip()
            for line in content.split("\n")
            if line.strip().startswith("http")
        ]

    def fetch_sitemap_index_urls_requests(content):
        soup = BeautifulSoup(content, "xml")
        urls = []
        for loc in soup.find_all("loc"):
            url = loc.text.strip()
            urls.extend(fetch_sitemap_urls_requests(url))
        return urls

    urls = []
    try:
        logger.info(f"Fetching sitemap using requests from URL: {sitemap_url}")
        response = requests.get(sitemap_url)
        response.raise_for_status()

        sitemap_type = identify_sitemap_type(response.text)

        if sitemap_type == "XML":
            urls = fetch_xml_sitemap_urls_requests(response.text)
        elif sitemap_type == "HTML":
            urls = fetch_html_sitemap_urls_requests(response.text)
        elif sitemap_type == "Text":
            urls = fetch_text_sitemap_urls_requests(response.text)
        elif sitemap_type == "Sitemap Index":
            urls = fetch_sitemap_index_urls_requests(response.text)
        else:
            logger.warning(f"Unknown sitemap type for URL: {sitemap_url}")

        logger.info(f"Found {len(urls)} URLs in sitemap using requests")
    except Exception as e:
        logger.error(f"Error fetching sitemap with requests: {e}")
    return urls


def identify_sitemap_type(sitemap_content):
    """
    Identifies the type of sitemap based on the provided content.

    Args:
        sitemap_content (str): The content of the sitemap.

    Returns:
        str: The identified sitemap type ('XML', 'HTML', 'Text', 'Sitemap Index', or 'Unknown').
    """
    try:
        logger.info("Identifying sitemap type")

        try:
            root = ET.fromstring(sitemap_content)
            tag = root.tag

            if "}" in tag:
                tag = tag.split("}", 1)[1].lower()
            else:
                tag = tag.lower()

            logger.debug(f"Root tag after parsing XML: {tag}")

            if tag == "sitemapindex":
                logger.info("Identified Sitemap Index")
                return "Sitemap Index"
            elif tag == "urlset":
                logger.info("Identified XML sitemap")
                return "XML"
        except ET.ParseError as xml_error:
            logger.debug(f"XML parsing failed: {xml_error}")

        if (
            sitemap_content.strip().lower().startswith("<!doctype html")
            or "<html" in sitemap_content.lower()
        ):
            logger.info("Identified HTML sitemap")
            return "HTML"

        lines = sitemap_content.strip().split("\n")
        if lines and all(
            parse_url(line.strip()).get("scheme") for line in lines if line.strip()
        ):
            logger.info("Identified Text sitemap")
            return "Text"

        logger.warning("Unable to identify sitemap type")
        return "Unknown"

    except Exception as e:
        logger.error(f"Error identifying sitemap type: {e}")
        return "Unknown"
