import asyncio
import traceback
import re
from concurrent.futures import ThreadPoolExecutor
from io import BytesIO

import aiohttp
from PIL import Image
from bs4 import BeautifulSoup

from app.utils.error_handling.exceptions import AppException
from utils.logger import setup_logger

logger = setup_logger(__name__)

async def get_image_resolution(url: str, session: aiohttp.ClientSession):
    """
    Determines the resolution of an image if the URL is valid.

    :param url: The URL of the image.
    :param session: The aiohttp client session.
    :return: Tuple of (width, height) if valid, else None.
    """
    if url.startswith(("http", "https")) and any(
        url.lower().endswith(ext) for ext in [".jpg", ".jpeg", ".webp", ".png", ".gif"]
    ):
        return await fetch_image(session, url)
    logger.debug(f"Skipping invalid image URL: {url}")
    return None


def extract_vin_from_soup(soup: BeautifulSoup):
    """
    Extracts the VIN from the BeautifulSoup object.

    :param soup: BeautifulSoup object of the page to scrape.
    :return: VIN string if found, else None.
    """
    # Search in <input> elements
    input_vin = soup.find("input", {"name": "vin"})
    if input_vin and VIN_PATTERN.fullmatch(input_vin.get("value", "")):
        logger.info("VIN found in input element")
        return input_vin["value"]

    # Search in <script> elements
    for script in soup.find_all("script"):
        if script.string:
            match = VIN_PATTERN.search(script.string)
            if match:
                logger.info("VIN found in script element")
                return match.group()

    # Search in all text content
    for text in soup.stripped_strings:
        match = VIN_PATTERN.search(text)
        if match:
            logger.info("VIN found in text content")
            return match.group()

    logger.warning("VIN not found in the soup")
    return None


async def fetch_image_size(session: aiohttp.ClientSession, url: str):
    """
    Fetches an image from the given URL and returns its size.

    :param session: The aiohttp client session.
    :param url: The URL of the image.
    :return: Tuple of (width, height) if successful, else None.
    """
    try:
        async with session.get(url, headers=HEADERS) as response:
            if response.status == 200:
                content = await response.read()
                image = Image.open(BytesIO(content))
                logger.debug(f"Successfully fetched image from {url}")
                return image.size
            else:
                logger.warning(
                    f"Failed to fetch image from {url} with status {response.status}"
                )
                return None
    except Exception as e:
        logger.error(f"Exception while fetching image from {url}: {e}")
        return None
