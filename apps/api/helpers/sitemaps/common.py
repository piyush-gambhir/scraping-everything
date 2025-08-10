from __future__ import annotations

from urllib.parse import urlparse
from utils.logger import setup_logger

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


def is_excluded(url: str, excluded_domains: set[str] = EXCLUDED_DOMAINS) -> bool:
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


