from motor.motor_asyncio import AsyncIOMotorClient
import os
from utils.logger import setup_logger

logger = setup_logger(__name__)


async def get_mongo_client(
    uri: str = os.getenv("MONGO_URI"),
    db_name: str = os.getenv("MONGO_DB_NAME"),
):
    try:
        client = AsyncIOMotorClient(uri)
        yield client[db_name]
    except Exception as e:
        logger.error(f"Failed to connect to MongoDB: {e}")
        raise
    finally:
        client.close()
