from scrapingbee import ScrapingBeeClient
import os
from dotenv import load_dotenv
from utils.logger import setup_logger

load_dotenv()

logger = setup_logger(__name__)

def get_scrapingbee_client(api_key: str = None) -> ScrapingBeeClient:
    """
    Initializes the ScrapingBee client with the provided API key or from environment variables.
    
    Args:
        api_key (str): Optional. The ScrapingBee API key. If not provided, the environment variable will be used.
        
    Returns:
        ScrapingBeeClient: The initialized ScrapingBee client.
        
    Raises:
        ValueError: If the API key is not provided or not found in the environment variables.
    """
    api_key = api_key or os.getenv("SCRAPINGBEE_API_KEY")
    if not api_key:
        logger.error("ScrapingBee API key is missing. Set it in the environment or pass it as an argument.")
        raise ValueError("ScrapingBee API key is required.")
    return ScrapingBeeClient(api_key=api_key)


scrapingbee_client = get_scrapingbee_client()

async def fetch_page_content(url: str) -> bytes:
    """
    Fetches the HTML content of a web page using ScrapingBee API with JavaScript rendering and premium proxy.
    
    Args:
        url (str): The URL of the page to scrape.
        
    Returns:
        bytes: The HTML content of the scraped page if successful.
        
    Raises:
        Exception: If the scraping operation fails.
    """
    try:
        response = scrapingbee_client.get(
            url,
            params={
                'render_js': 'true',
                'premium_proxy': 'true',
                'timeout': 60000
            }
        )
        
        if response.status_code == 200:
            logger.info(f"Successfully scraped {url}")
            return response.content
        
        logger.error(f"Failed to scrape {url}. Status code: {response.status_code}")
        raise Exception(f"Scraping failed with status code: {response.status_code}")
    
    except Exception as e:
        logger.error(f"Error scraping {url}: {str(e)}")
        raise Exception(f"Scraping failed: {str(e)}")
