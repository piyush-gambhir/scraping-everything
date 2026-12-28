import os
import boto3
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

    def _initialize_client(self):
        """Initialize the AWS client for the specified service."""
        try:
            logger.info(
                "Initializing %s client for thread %s. Service: %s",
                self.service_name,
                threading.current_thread().name,
                self.service_name,
            )
            kwargs = build_client_kwargs(
                self.service_name,
                region=self.aws_region,
                access_key_id=self.aws_access_key_id,
                secret_access_key=self.aws_secret_access_key,
            )
            client = boto3.client(self.service_name, **kwargs)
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

    def get_client(self):
        client = getattr(self._local_storage, "client", None)
        if client is None:
            client = self._local_storage.client = self._initialize_client()
        return client

    def close_client(self):
        client = getattr(self._local_storage, "client", None)
        if client is not None:
            self._local_storage.client = None
            client.close()
