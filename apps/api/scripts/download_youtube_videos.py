import asyncio
from bs4 import BeautifulSoup
from concurrent.futures import ProcessPoolExecutor, as_completed

from utils.logger import setup_logger
from utils.csv import write_csv

from helpers.youtube.extract_youtube_urls_from_soup import (
    extract_youtube_urls_from_soup,
)
from helpers.youtube.download_youtube_video import (
    download_youtube_video_ytdlp as download_youtube_video,
)

logger = setup_logger(__name__)


async def main():
    html_file_path = "./tmp/html.html"
    with open(html_file_path, "r", encoding="utf-8") as file:
        html_content = file.read()
    soup = BeautifulSoup(html_content, "lxml")
    urls = extract_youtube_urls_from_soup(soup)

    logger.debug("Extracted %d URLs", len(urls))

    write_csv(
        output_file_path="./tmp/youtube_urls.csv",
        rows=[{"url": url} for url in urls],
        field_names=["url"],
    )

    logger.debug("Downloading videos")

    with ProcessPoolExecutor(max_workers=4) as executor:
        futures = [
            executor.submit(download_youtube_video, url) for i, url in enumerate(urls)
        ]
        for future in as_completed(futures):
            result = future.result()
            if result.success:
                logger.info("Downloaded video: %s", result.data["title"])  # type: ignore[index]
            else:
                logger.error("Failed to download video: %s", result.error.message)

    logger.info("Downloaded all videos")


if __name__ == "__main__":
    asyncio.run(main())
