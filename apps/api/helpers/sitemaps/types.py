import xml.etree.ElementTree as ET

from utils.logger import setup_logger
from utils.url import parse_url

logger = setup_logger(__name__)


def identify_sitemap_type(sitemap_content: str) -> str:
    try:
        logger.info("Identifying sitemap type")

        try:
            root = ET.fromstring(sitemap_content)
            tag = root.tag

            if "}" in tag:
                tag = tag.split("}", 1)[1].lower()
            else:
                tag = tag.lower()

            logger.debug("Root tag after parsing XML: %s", tag)

            if tag == "sitemapindex":
                logger.info("Identified Sitemap Index")
                return "Sitemap Index"
            elif tag == "urlset":
                logger.info("Identified XML sitemap")
                return "XML"
        except ET.ParseError as xml_error:
            logger.debug("XML parsing failed: %s", xml_error)

        if (
            sitemap_content.strip().lower().startswith("<!doctype html")
            or "<html" in sitemap_content.lower()
        ):
            logger.info("Identified HTML sitemap")
            return "HTML"

        lines = sitemap_content.strip().splitlines()
        if lines and all(
            parse_url(line.strip()).get("scheme") for line in lines if line.strip()
        ):
            logger.info("Identified Text sitemap")
            return "Text"

        logger.warning("Unable to identify sitemap type")
        return "Unknown"

    except Exception as e:
        logger.error("Error identifying sitemap type: %s", e)
        return "Unknown"
