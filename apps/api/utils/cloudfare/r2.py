import threading
import boto3
from botocore.client import Config
from botocore.exceptions import BotoCoreError
import os

from utils.logger import setup_logger

logger = setup_logger(__name__)


class R2ClientManager:
    _local_storage = threading.local()

    def __init__(
        self,
        account_id: str = os.getenv("R2_ACCOUNT_ID"),
        access_key: str = os.getenv("R2_ACCESS_KEY"),
        secret_key: str = os.getenv("R2_SECRET_KEY"),
        bucket_name: str = os.getenv("R2_BUCKET_NAME"),
    ):
        """
        Initializes the R2Helper with the necessary credentials and bucket information.

        Args:
            account_id (str): Cloudflare Account ID.
            access_key (str): R2 Access Key ID.
            secret_key (str): R2 Secret Access Key.
            bucket_name (str): Name of the R2 bucket to interact with.
            logger (logging.Logger): Logger instance for logging activities.
        """
        self.logger = logger
        self.bucket_name = bucket_name
        self.endpoint_url = f"https://{account_id}.r2.cloudflarestorage.com"

        # Initialize an empty dict for this thread if it doesn't exist
        if not hasattr(self._local_storage, "client"):
            self._local_storage.client = None

    def _create_client(self):
        """Creates a new S3 client for interacting with R2."""
        try:
            self.logger.info(
                f"Creating S3 client for bucket '{self.bucket_name}' at '{self.endpoint_url}'."
            )
            client = boto3.client(
                "s3",
                region_name="auto",
                endpoint_url=self.endpoint_url,
                aws_access_key_id=self.access_key,
                aws_secret_access_key=self.secret_key,
                config=Config(signature_version="s3v4"),
            )
            self.logger.info(f"S3 client created successfully.")
            return client
        except BotoCoreError as e:
            self.logger.error(f"Failed to create S3 client: {e}")
            return None

    def get_client(self):
        """
        Returns the S3 client instance for the current thread.
        If the client doesn't exist, it creates a new one.
        """
        if self._local_storage.client is None:
            self._local_storage.client = self._create_client()
        return self._local_storage.client
