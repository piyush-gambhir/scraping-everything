import re
import requests
from requests.adapters import HTTPAdapter
from urllib3.util.retry import Retry
import urllib.robotparser as robotparser
from urllib.parse import urlparse
from functools import lru_cache
from app.config import settings

from utils.logger import setup_logger
from utils.url import ensure_protocol

logger = setup_logger(__name__)


def extract_sitemaps_from_robots(website_url, timeout=10, retries=3):
    robots_url = ensure_protocol(website_url) + "/robots.txt"
    session = requests.Session()
    retry = Retry(
        total=retries,
        backoff_factor=1,
        status_forcelist=[429, 500, 502, 503, 504],
        allowed_methods=["GET"],
    )
    adapter = HTTPAdapter(max_retries=retry)
    session.mount("http://", adapter)
    session.mount("https://", adapter)
    try:
        response = session.get(robots_url, timeout=timeout)
        if response.status_code == 200:
            sitemaps = re.findall(r"Sitemap:\s*(\S+)", response.text, re.I)
            logger.info("Found %d sitemap(s) in robots.txt", len(sitemaps))
            return sitemaps
        else:
            logger.warning("robots.txt returned status %s", response.status_code)
    except Exception as e:
        logger.warning("Failed to fetch robots.txt from %s: %s", robots_url, str(e))
    return []


@lru_cache(maxsize=1024)
def _robots_can_fetch_cached(base: str, url: str, user_agent: str) -> bool:
    try:
        rp = robotparser.RobotFileParser()
        rp.set_url(f"{base}/robots.txt")
        rp.read()
        return rp.can_fetch(user_agent, url)
    except Exception:
        return True


def is_allowed_by_robots(url: str, user_agent: str = "*") -> bool:
    """Check robots.txt allow rules for a given URL.

    Fallback to allowing if robots cannot be fetched or parsed.
    """
    try:
        parsed = urlparse(url)
        base = f"{parsed.scheme}://{parsed.netloc}"
        robots_url = f"{base}/robots.txt"

        return _robots_can_fetch_cached(base, url, user_agent)
    except Exception:
        return True
