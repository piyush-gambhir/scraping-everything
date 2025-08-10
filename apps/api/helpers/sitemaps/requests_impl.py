from bs4 import BeautifulSoup
import requests

from utils.logger import setup_logger

from .types import identify_sitemap_type

logger = setup_logger(__name__)


def _fetch_xml_sitemap_urls_requests(content):
    soup = BeautifulSoup(content, "xml")
    urls = []
    for loc in soup.find_all("loc"):
        url = loc.text.strip()
        if url.endswith(".xml"):
            logger.debug("Found nested sitemap: %s", url)
            urls.extend(fetch_sitemap_urls_requests(url))
        else:
            urls.append(url)
    return urls


def _fetch_html_sitemap_urls_requests(content):
    soup = BeautifulSoup(content, "html.parser")
    return [
        a["href"] for a in soup.find_all("a", href=True) if a["href"].startswith("http")
    ]


def _fetch_text_sitemap_urls_requests(content):
    return [
        line.strip() for line in content.split("\n") if line.strip().startswith("http")
    ]


def fetch_sitemap_urls_requests(sitemap_url, timeout: int = 30):
    urls = []
    try:
        logger.info("Fetching sitemap via requests: %s", sitemap_url)
        response = requests.get(sitemap_url, timeout=timeout)
        response.raise_for_status()

        sitemap_type = identify_sitemap_type(response.text)

        if sitemap_type == "XML":
            urls = _fetch_xml_sitemap_urls_requests(response.text)
        elif sitemap_type == "HTML":
            urls = _fetch_html_sitemap_urls_requests(response.text)
        elif sitemap_type == "Text":
            urls = _fetch_text_sitemap_urls_requests(response.text)
        elif sitemap_type == "Sitemap Index":
            urls = _fetch_xml_sitemap_urls_requests(response.text)
        else:
            logger.warning("Unknown sitemap type for URL: %s", sitemap_url)

        logger.info("Found %d URLs in sitemap using requests", len(urls))
    except Exception as e:
        logger.error("Error fetching sitemap with requests: %s", e)
    return urls
