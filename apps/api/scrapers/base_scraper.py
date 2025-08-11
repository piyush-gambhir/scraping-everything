from abc import ABC, abstractmethod
from typing import Optional, Dict, Any, List
from pydantic import BaseModel
from enum import Enum
import asyncio
import structlog

logger = structlog.get_logger()


class ScrapingMode(Enum):
    STATIC = "static"
    DYNAMIC = "dynamic"
    INTERACTIVE = "interactive"


class BrowserConfig(BaseModel):
    headless: bool = True
    timeout: int = 30
    wait_for_selector: Optional[str] = None
    wait_for_timeout: int = 5000
    viewport_width: int = 1920
    viewport_height: int = 1080
    user_agent: Optional[str] = None
    extra_headers: Dict[str, str] = {}
    cookies: List[Dict[str, Any]] = []
    proxy_url: Optional[str] = None
    device: Optional[str] = None  # "desktop" | "mobile"


class ScrapingResult(BaseModel):
    url: str
    content: str
    metadata: Dict[str, Any]
    success: bool
    error_message: Optional[str] = None
    load_time: float
    content_length: int
    status_code: Optional[int] = None


class BaseScraper(ABC):
    def __init__(self, config: BrowserConfig):
        self.config = config
        self.session_cookies: List[Dict[str, Any]] = []

    @abstractmethod
    async def scrape(self, url: str, **kwargs) -> ScrapingResult:
        """Scrape content from URL"""
        pass

    @abstractmethod
    async def cleanup(self):
        """Clean up resources"""
        pass

    def _extract_metadata(self, content: str, url: str) -> Dict[str, Any]:
        """Extract basic metadata from content"""
        from bs4 import BeautifulSoup

        try:
            soup = BeautifulSoup(content, "html.parser")

            metadata = {
                "title": "",
                "description": "",
                "canonical_url": url,
                "language": "",
                "author": "",
                "published_date": "",
                "modified_date": "",
                "keywords": [],
                "images": [],
                "links": [],
                "schema_org": [],
            }

            # Title
            title_tag = soup.find("title")
            if title_tag:
                metadata["title"] = title_tag.get_text().strip()

            # Meta description
            desc_tag = soup.find("meta", attrs={"name": "description"})
            if desc_tag:
                metadata["description"] = desc_tag.get("content", "").strip()

            # Canonical URL
            canonical_tag = soup.find("link", attrs={"rel": "canonical"})
            if canonical_tag:
                metadata["canonical_url"] = canonical_tag.get("href", url)

            # Language
            html_tag = soup.find("html")
            if html_tag:
                metadata["language"] = html_tag.get("lang", "")

            # Author
            author_tag = soup.find("meta", attrs={"name": "author"})
            if author_tag:
                metadata["author"] = author_tag.get("content", "").strip()

            # Keywords
            keywords_tag = soup.find("meta", attrs={"name": "keywords"})
            if keywords_tag:
                keywords = keywords_tag.get("content", "").strip()
                metadata["keywords"] = [
                    k.strip() for k in keywords.split(",") if k.strip()
                ]

            # Images
            images = soup.find_all("img")
            metadata["images"] = [
                {
                    "src": img.get("src", ""),
                    "alt": img.get("alt", ""),
                    "title": img.get("title", ""),
                }
                for img in images[:10]  # Limit to first 10 images
            ]

            # Links
            links = soup.find_all("a", href=True)
            metadata["links"] = [
                {
                    "href": link.get("href", ""),
                    "text": link.get_text().strip()[:100],  # Limit text length
                    "rel": link.get("rel", []),
                }
                for link in links[:20]  # Limit to first 20 links
            ]

            # Schema.org structured data
            schema_scripts = soup.find_all("script", type="application/ld+json")
            for script in schema_scripts:
                try:
                    import json

                    schema_data = json.loads(script.string)
                    metadata["schema_org"].append(schema_data)
                except:
                    continue

            return metadata

        except Exception as e:
            logger.error("Failed to extract metadata", error=str(e), url=url)
            return {
                "title": "",
                "description": "",
                "canonical_url": url,
                "error": str(e),
            }

    def _clean_content(self, content: str) -> str:
        """Clean and optimize HTML content for LLM processing"""
        from bs4 import BeautifulSoup

        try:
            soup = BeautifulSoup(content, "html.parser")

            # Remove unwanted elements
            unwanted_tags = [
                "script",
                "style",
                "nav",
                "header",
                "footer",
                "aside",
                "advertisement",
                "ads",
                "sidebar",
            ]

            for tag_name in unwanted_tags:
                for tag in soup.find_all(tag_name):
                    tag.decompose()

            # Remove elements with common ad/navigation classes
            unwanted_classes = [
                "advertisement",
                "ads",
                "sidebar",
                "navigation",
                "nav",
                "header",
                "footer",
                "menu",
                "social",
                "share",
                "related",
                "comments",
            ]

            for class_name in unwanted_classes:
                for tag in soup.find_all(
                    class_=lambda x: x and class_name in " ".join(x).lower()
                ):
                    tag.decompose()

            # Focus on main content areas
            main_content = None
            for selector in [
                "main",
                "article",
                '[role="main"]',
                ".content",
                "#content",
            ]:
                main_content = soup.select_one(selector)
                if main_content:
                    break

            if main_content:
                content = str(main_content)
            else:
                content = str(soup.body) if soup.body else str(soup)

            # Additional cleanup
            soup = BeautifulSoup(content, "html.parser")

            # Remove empty elements
            for tag in soup.find_all():
                if not tag.get_text(strip=True) and not tag.find_all(
                    ["img", "video", "iframe"]
                ):
                    tag.decompose()

            # Convert to text while preserving some structure
            text_content = soup.get_text(separator="\n", strip=True)

            # Clean up excessive whitespace
            lines = [line.strip() for line in text_content.split("\n")]
            lines = [line for line in lines if line]  # Remove empty lines

            return "\n".join(lines)

        except Exception as e:
            logger.error("Failed to clean content", error=str(e))
            return content
