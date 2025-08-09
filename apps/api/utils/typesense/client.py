import os
from typesense import Client
from dotenv import load_dotenv

from utils.logger import setup_logger

logger = setup_logger(__name__)

load_dotenv()


def initialize_typesense_client():
    try:
        logger.debug("Initializing Typesense client")
        client = Client(
            {
                "api_key": os.getenv("TYPESENSE_API_KEY"),
                "nodes": [
                    {
                        "host": os.getenv("TYPESENSE_HOST"),
                        "port": os.getenv("TYPESENSE_PORT"),
                        "protocol": os.getenv("TYPESENSE_PROTOCOL"),
                    }
                ],
                "connection_timeout_seconds": 2,
            }
        )
        logger.info("Typesense client initialized successfully")
        return client
    except Exception as e:
        logger.error(f"Error initializing Typesense client: {e}")
        raise e
