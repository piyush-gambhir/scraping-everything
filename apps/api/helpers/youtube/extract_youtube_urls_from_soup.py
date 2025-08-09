from utils.logger import setup_logger

logger = setup_logger(__name__)


def extract_youtube_urls_from_soup(html_soup):
    """
    Extract YouTube URLs from a BeautifulSoup object.

    Args:
        html_soup (BeautifulSoup): Pre-parsed BeautifulSoup object of the HTML content.

    Returns:
        list: A list of unique YouTube video URLs.
    """
    logger.info("Starting YouTube URL extraction from BeautifulSoup object.")
    try:
        thumbnails = html_soup.find_all("a", {"id": "thumbnail"})
        urls = []

        for thumbnail in thumbnails:
            href = thumbnail.get("href")
            if href and "/watch?v=" in href:
                full_url = "https://www.youtube.com" + href
                urls.append(full_url)

        # Remove duplicates
        unique_urls = list(set(urls))
        logger.info(f"Extracted {len(unique_urls)} unique YouTube URLs.")
        return unique_urls
    except Exception as e:
        logger.error(f"An error occurred during URL extraction: {e}")
        return []
