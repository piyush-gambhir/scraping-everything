import asyncio
from motor.motor_asyncio import AsyncIOMotorClient
import threading

from utils.logger import setup_logger

logger = setup_logger(__name__)


class MongoClientManager:

    def __init__(self, uri, db_name):
        """Initialize MongoClientManager for a specific MongoDB connection.

        Args:
            uri (str): MongoDB URI connection string
            db_name (str): Name of the database to connect to
        """
        self.uri = uri or "mongodb://localhost:27017"
        self.db_name = db_name or "the-scraping-project"
        self._local_storage = threading.local()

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
            raise

    async def get_client_and_db(self):
        loop = asyncio.get_running_loop()
        clients = self._local_storage.__dict__.setdefault("clients", {})
        # Concurrent initializers in one loop must share one client.
        if loop not in clients:
            clients[loop] = loop.create_task(self._initialize_client())
        task = clients[loop]
        try:
            client = await asyncio.shield(task)
        except Exception:
            if clients.get(loop) is task:
                clients.pop(loop)
            raise
        return client, client[self.db_name]

    async def close_client(self):
        clients = getattr(self._local_storage, "clients", {})
        task = clients.pop(asyncio.get_running_loop(), None)
        if task is not None:
            client = await task
            if client is not None:
                client.close()
