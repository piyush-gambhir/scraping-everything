from motor.motor_asyncio import AsyncIOMotorClient

from utils.logger import setup_logger

logger = setup_logger(__name__)


async def get_mongo_client(uri: str, db_name: str):
    """
    Helper function to get the MongoDB client and connect to a database asynchronously.

    :param uri: MongoDB URI connection string
    :param db_name: Name of the database to connect to
    :return: Tuple of (client, database)
    """
    logger.info(f"Attempting to connect to MongoDB at {uri} for database '{db_name}'")
    client = AsyncIOMotorClient(uri)
    db = client[db_name]
    logger.info(f"Successfully connected to database '{db_name}'")
    return client, db


def close_mongo_client(client):
    """
    Helper function to close the MongoDB client connection.

    :param client: MongoClient object
    """
    client.close()
    print("MongoDB connection closed.")
