import os
import aioboto3
from botocore.exceptions import NoCredentialsError
import threading

from utils.logger import setup_logger

logger = setup_logger(__name__)


class BotoClientManager:
    _local_storage = threading.local()

    def __init__(
        self,
        service_name,
        aws_access_key_id=None,
        aws_secret_access_key=None,
        aws_region=None,
    ):
        """Initialize BotoClientManager for a specific AWS service.

        Args:
            service_name (str): Name of AWS service (e.g. 's3', 'sqs', etc)
            aws_access_key_id (str): AWS access key ID
            aws_secret_access_key (str): AWS secret access key
            aws_region (str): AWS region
        """
        self.service_name = service_name
        self.aws_access_key_id = aws_access_key_id
        self.aws_secret_access_key = aws_secret_access_key
        self.aws_region = aws_region
        # Initialize an empty dict for this thread if it doesn't exist
        if not hasattr(self._local_storage, "clients"):
            self._local_storage.clients = {}

    async def _initialize_client(self):
        """Initialize the AWS client for the specified service."""
        try:
            logger.info(
                f"Initializing {self.service_name} client for thread {threading.current_thread().name}. Service: {self.service_name}"
            )
            session = aioboto3.Session()
            if os.getenv("ENVIRONMENT") == "development":
                client = await session.client(
                    self.service_name,
                    region_name=os.getenv("AWS_REGION")
                    if self.aws_region is None
                    else self.aws_region,
                    aws_access_key_id=os.getenv("AWS_ACCESS_KEY_ID")
                    if self.aws_access_key_id is None
                    else self.aws_access_key_id,
                    aws_secret_access_key=os.getenv("AWS_SECRET_ACCESS_KEY")
                    if self.aws_secret_access_key is None
                    else self.aws_secret_access_key,
                ).__aenter__()
            else:
                client = await session.client(self.service_name).__aenter__()
            logger.info(
                f"{self.service_name} client initialized successfully for thread {threading.current_thread().name}. Service: {self.service_name}"
            )
            return client
        except NoCredentialsError:
            logger.error(
                f"AWS Credentials not available for service: {self.service_name}"
            )
            return None

    async def get_client(self):
        """Get or create a thread-local AWS client instance."""
        if self.service_name not in self._local_storage.clients:
            self._local_storage.clients[
                self.service_name
            ] = await self._initialize_client()
        return self._local_storage.clients[self.service_name]

    async def close_client(self):
        """Close the AWS client by shutting down the HTTP session."""
        if (
            self.service_name in self._local_storage.clients
            and self._local_storage.clients[self.service_name]
        ):
            try:
                logger.info(
                    f"Closing AWS client HTTP session for thread {threading.current_thread().name}. Service: {self.service_name}"
                )
                await self._local_storage.clients[self.service_name].__aexit__(
                    None, None, None
                )
                del self._local_storage.clients[self.service_name]
                logger.info(
                    f"AWS client closed successfully for thread {threading.current_thread().name}. Service: {self.service_name}"
                )
            except Exception as e:
                logger.error(
                    f"Error closing AWS client for thread {threading.current_thread().name}. Service: {self.service_name}. Error: {e}"
                )
