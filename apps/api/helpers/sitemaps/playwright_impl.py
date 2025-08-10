from __future__ import annotations

from bs4 import BeautifulSoup
from lxml import etree
from collections import deque
from urllib.parse import urlparse
import re

from utils.logger import setup_logger
from utils.playwright._sync.navigation import navigate_to_url
from helpers.sitemaps.types import identify_sitemap_type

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


def is_excluded(url: str, excluded_domains: set[str]) -> bool:
    try:
        parsed_url = urlparse(url)
        domain = (parsed_url.hostname or "").lower()
        return any(
            domain == excluded_domain or domain.endswith(f".{excluded_domain}")
            for excluded_domain in excluded_domains
        )
    except Exception as exc:  # noqa: BLE001
        logger.error("Error parsing URL for exclusion: %s. Error: %s", url, exc)
        return False


def fetch_sitemap_urls_playwright(browser, sitemap_url: str, visited: set[str] | None = None, max_depth: int = 10):
    if visited is None:
        visited = set()
    sitemap_urls: set[str] = set()
    sitemap_types_found: set[str] = set()
    sitemap_accessibility = False
    sitemap_accessibility_message = ""

    queue = deque()
    queue.append((sitemap_url, 0))

    try:
        while queue:
            current_sitemap, depth = queue.popleft()
            current_sitemap_lower = current_sitemap.lower()

            if is_excluded(current_sitemap_lower, EXCLUDED_DOMAINS):
                logger.debug("Skipping excluded sitemap domain: %s", current_sitemap)
                continue

            if current_sitemap in visited:
                logger.debug("Already visited sitemap: %s. Skipping.", current_sitemap)
                continue
            if depth > max_depth:
                logger.warning(
                    "Maximum sitemap nesting depth reached at: %s. Skipping further nesting.",
                    current_sitemap,
                )
                continue

            visited.add(current_sitemap)
            logger.info("Fetching sitemap using Playwright: %s at depth %d", current_sitemap, depth)

            context = None
            page = None
            try:
                browser_context = browser.new_context()
                page = browser_context.new_page()
                navigate_to_url(page, current_sitemap)
                sitemap_content = page.content()
                if not sitemap_content:
                    logger.warning("Failed to fetch sitemap: no content")
                    sitemap_accessibility_message += f"Failed to fetch sitemap {current_sitemap}: empty content\n"
                    continue
            except Exception as fetch_error:  # noqa: BLE001
                logger.error("Error fetching sitemap %s: %s", current_sitemap, str(fetch_error))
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

            logger.debug("Sitemap type identified as: %s", sitemap_type)

            extracted_urls: list[str] = []
            try:
                if sitemap_type in ["XML", "Sitemap Index"]:
                    parser = etree.XMLParser(recover=True)
                    root = etree.fromstring(sitemap_content.encode("utf-8"), parser=parser)
                    namespaces = root.nsmap
                    if None in namespaces:
                        namespaces["default"] = namespaces.pop(None)
                    loc_elements = root.xpath("//default:loc", namespaces=namespaces)
                    extracted_urls = [loc.text.strip() for loc in loc_elements if loc.text]

                elif sitemap_type in ["HTML", "Unknown"]:
                    soup = BeautifulSoup(sitemap_content, "html.parser")
                    extracted_urls = [
                        link["href"].strip()
                        for link in soup.find_all("a", href=True)
                        if link["href"].startswith("http")
                    ]

                elif sitemap_type == "Text":
                    extracted_urls = [
                        line.strip() for line in sitemap_content.split("\n") if line.strip().startswith("http")
                    ]

                logger.debug(
                    "Found %d URLs in %s sitemap: %s", len(extracted_urls), sitemap_type, current_sitemap
                )

            except (etree.XMLSyntaxError, Exception) as parse_error:  # noqa: BLE001
                logger.error("%s parsing error for sitemap %s: %s", sitemap_type, current_sitemap, str(parse_error))
                sitemap_accessibility_message += f"{sitemap_type} parsing error for sitemap {current_sitemap}: {str(parse_error)}\n"
                continue

            for url in extracted_urls:
                url_lower = url.lower()
                if is_excluded(url_lower, EXCLUDED_DOMAINS):
                    continue
                is_sitemap = re.search(r"(sitemap.*\.xml(\.gz)?$)|(\.xml$)", url_lower)
                if is_sitemap:
                    queue.append((url, depth + 1))
                else:
                    sitemap_urls.add(url)

        sitemap_accessibility_message += f"Finished processing sitemap: {sitemap_url}\n"

    except Exception as exc:  # noqa: BLE001
        sitemap_accessibility_message += (
            f"Error fetching sitemap with Playwright: {str(exc)}\n"
        )
        logger.error("Error fetching sitemap with Playwright: %s", str(exc))

    logger.info("Extracted %d URLs from sitemap(s): %s", len(sitemap_urls), sitemap_url)
    return (
        sitemap_accessibility,
        sitemap_accessibility_message,
        list(sitemap_urls),
        ", ".join(sitemap_types_found),
    )


