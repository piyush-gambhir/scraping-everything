import aiomysql
import asyncio
from contextvars import ContextVar
from utils.logger import setup_logger

logger = setup_logger(__name__)


class MySQLClientManager:
    _client_context = ContextVar("mysql_client", default=None)

    def __init__(self, host, port, user, password, db_name):
        """
        Initialize MySQLClientManager for a specific MySQL connection.

        Args:
            host (str): MySQL host (e.g., "localhost").
            port (int): MySQL port (usually 3306).
            user (str): MySQL username.
            password (str): MySQL password.
            db_name (str): Name of the database to connect to.
        """
        self.host = host
        self.port = port
        self.user = user
        self.password = password
        self.db_name = db_name

    async def _initialize_client(self):
        """
        Initialize the MySQL client connection.
        """
        try:
            logger.info(
                f"Initializing MySQL client for task {id(asyncio.current_task())}."
                f" Database: {self.db_name}"
            )
            client = await aiomysql.connect(
                host=self.host,
                port=self.port,
                user=self.user,
                password=self.password,
                db=self.db_name,
                autocommit=True,
            )
            logger.info(
                f"MySQL client initialized successfully for task {id(asyncio.current_task())}."
                f" Database: {self.db_name}"
            )
            return client
        except Exception as e:
            logger.error(
                f"Error initializing MySQL client for task {id(asyncio.current_task())}."
                f" Error: {e}"
            )
            return None

    async def get_client_and_db(self):
        """
        Get or create an async task-local MySQL client instance.

        Returns:
            aiomysql.Connection: MySQL connection object
        """
        client = self._client_context.get()
        if client is None:
            client = await self._initialize_client()
            self._client_context.set(client)
        return client

    async def close_client(self):
        """
        Close the MySQL client connection for the current asyncio task.
        """
        client = self._client_context.get()
        if client:
            try:
                logger.info(
                    f"Closing MySQL client for task {id(asyncio.current_task())}."
                    f" Database: {self.db_name}"
                )
                await client.ensure_closed()
                self._client_context.set(None)
                logger.info(
                    f"MySQL client closed successfully for task {id(asyncio.current_task())}."
                    f" Database: {self.db_name}"
                )
            except Exception as e:
                logger.error(
                    f"Error closing MySQL client for task {id(asyncio.current_task())}."
                    f" Database: {self.db_name}. Error: {e}"
                )
