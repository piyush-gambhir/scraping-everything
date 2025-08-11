from motor.motor_asyncio import AsyncIOMotorClient
import threading

from utils.logger import setup_logger

logger = setup_logger(__name__)


class MongoClientManager:
    _local_storage = threading.local()

    def __init__(self, uri, db_name):
        """Initialize MongoClientManager for a specific MongoDB connection.

        Args:
            uri (str): MongoDB URI connection string
            db_name (str): Name of the database to connect to
        """
        # Defaults when not provided
        self.uri = uri or "mongodb://localhost:27017"
        self.db_name = db_name or "the-scraping-project"
        # Initialize an empty dict for this thread if it doesn't exist
        if not hasattr(self._local_storage, "clients"):
            self._local_storage.clients = {}

    async def _initialize_client(self):
        """Initialize the MongoDB client connection."""
        try:
            logger.debug(
                f"Initializing MongoDB client for thread {threading.current_thread().name}. Database: {self.db_name}"
            )
            client = AsyncIOMotorClient(self.uri)
            logger.info(
                f"MongoDB client initialized successfully for thread {threading.current_thread().name}. Database: {self.db_name}"
            )
            return client
        except Exception as e:
            logger.error(
                f"Error initializing MongoDB client for thread {threading.current_thread().name}. Error: {e}"
            )
            return None

    async def get_client_and_db(self):
        """Get or create a thread-local MongoDB client instance and its associated database.

        Returns:
            tuple: (client, database)
        """
        if self.db_name not in self._local_storage.clients:
            self._local_storage.clients[self.db_name] = await self._initialize_client()
        client = self._local_storage.clients[self.db_name]
        return client, client[self.db_name]

    async def close_client(self):
        """Close the MongoDB client connection for the current thread."""
        if (
            self.db_name in self._local_storage.clients
            and self._local_storage.clients[self.db_name]
        ):
            try:
                logger.debug(
                    f"Closing MongoDB client for thread {threading.current_thread().name}. Database: {self.db_name}"
                )
                self._local_storage.clients[self.db_name].close()
                del self._local_storage.clients[self.db_name]
                logger.info(
                    f"MongoDB client closed successfully for thread {threading.current_thread().name}. Database: {self.db_name}"
                )
            except Exception as e:
                logger.error(
                    f"Error closing MongoDB client for thread {threading.current_thread().name}. Database: {self.db_name}. Error: {e}"
                )
