import os
import json
import requests
from utils.logger import setup_logger
from playwright.sync_api import sync_playwright

logger = setup_logger(__name__)


def download_instagram_reel(url):
    """
    Downloads an Instagram reel given its URL

    Args:
        url (str): URL of the Instagram reel

    Returns:
        str: Path to downloaded video file or None if download fails
    """
    try:
        with sync_playwright() as p:
            # Launch browser
            browser = p.chromium.launch(headless=True)
            context = browser.new_context()
            page = context.new_page()

            # Navigate to Instagram reel
            page.goto(url)

            # Wait for video element to load
            page.wait_for_selector("video")

            # Get video source URL
            video_url = page.eval_on_selector("video", "el => el.src")

            if not video_url:
                logger.error("Could not find video URL")
                return None

            # Create downloads directory if it doesn't exist
            os.makedirs("downloads", exist_ok=True)

            # Extract reel ID from URL for filename
            reel_id = url.split("/")[-2]
            output_path = f"downloads/reel_{reel_id}.mp4"

            # Download video file
            response = requests.get(video_url, stream=True)
            if response.status_code == 200:
                with open(output_path, "wb") as f:
                    for chunk in response.iter_content(chunk_size=1024 * 1024):
                        if chunk:
                            f.write(chunk)
                logger.info(f"Successfully downloaded reel to {output_path}")
                return output_path
            else:
                logger.error(
                    f"Failed to download video: Status code {response.status_code}"
                )
                return None

    except Exception as e:
        logger.error(f"An error occurred: {str(e)}")
        return None
    finally:
        if "browser" in locals():
            browser.close()


if __name__ == "__main__":
    # Example usage
    reel_url = input("Enter Instagram reel URL: ")
    download_instagram_reel(reel_url)
