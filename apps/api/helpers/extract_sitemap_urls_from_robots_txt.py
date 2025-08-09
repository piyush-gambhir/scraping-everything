import re
import requests

from utils.logger import setup_logger
from utils.url import ensure_protocol

logger = setup_logger(__name__)


def extract_sitemaps_from_robots(website_url, timeout=10, retries=3):
    """
    Extracts sitemap URLs from the website's robots.txt file.
    """
    robots_url = ensure_protocol(website_url) + "/robots.txt"
    session = requests.Session()
    retry = requests.adapters.Retry(
        total=retries,
        backoff_factor=1,
        status_forcelist=[429, 500, 502, 503, 504],
        allowed_methods=["GET"],
    )
    adapter = requests.adapters.HTTPAdapter(max_retries=retry)
    session.mount("http://", adapter)
    session.mount("https://", adapter)
    try:
        response = session.get(robots_url, timeout=timeout)
        if response.status_code == 200:
            sitemaps = re.findall(r"Sitemap:\s*(\S+)", response.text, re.I)
            logger.info(f"Found {len(sitemaps)} sitemap(s) in robots.txt")
            return sitemaps
        else:
            logger.warning(f"robots.txt returned status {response.status_code}")
    except Exception as e:
        logger.warning(f"Failed to fetch robots.txt from {robots_url}: {str(e)}")
    return []
