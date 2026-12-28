import asyncio
import aioboto3
from botocore.exceptions import NoCredentialsError
import threading

from utils.logger import setup_logger
from utils.aws.common import build_client_kwargs

logger = setup_logger(__name__)


class BotoClientManager:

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
        self._local_storage = threading.local()

    async def _initialize_client(self):
        """Initialize the AWS client for the specified service."""
        try:
            logger.info(
                "Initializing %s client for thread %s. Service: %s",
                self.service_name,
                threading.current_thread().name,
                self.service_name,
            )
            session = aioboto3.Session()
            kwargs = build_client_kwargs(
                self.service_name,
                region=self.aws_region,
                access_key_id=self.aws_access_key_id,
                secret_access_key=self.aws_secret_access_key,
            )
            client = await session.client(self.service_name, **kwargs).__aenter__()
            logger.info(
                "%s client initialized successfully for thread %s. Service: %s",
                self.service_name,
                threading.current_thread().name,
                self.service_name,
            )
            return client
        except NoCredentialsError:
            logger.error(
                "AWS Credentials not available for service: %s", self.service_name
            )
            return None

    async def get_client(self):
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
        if client is None and clients.get(loop) is task:
            clients.pop(loop)
        return client

    async def close_client(self):
        clients = getattr(self._local_storage, "clients", {})
        task = clients.pop(asyncio.get_running_loop(), None)
        if task is not None:
            client = await task
            if client is not None:
                await client.__aexit__(None, None, None)
