import threading
import os
import importlib

from utils.logger import setup_logger

logger = setup_logger(__name__)


def _require_boto3():
    try:
        boto3 = importlib.import_module("boto3")
        botocore_client = importlib.import_module("botocore.client")
        botocore_exceptions = importlib.import_module("botocore.exceptions")
        config_cls = getattr(botocore_client, "Config")
        return boto3, config_cls, botocore_exceptions
    except ModuleNotFoundError as exc:
        raise RuntimeError(
            "boto3/botocore is required for Cloudflare R2. Install with 'pip install boto3 botocore'"
        ) from exc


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
        Initializes the R2 helper with the necessary credentials and bucket information.

        Args:
            account_id (str): Cloudflare Account ID.
            access_key (str): R2 Access Key ID.
            secret_key (str): R2 Secret Access Key.
            bucket_name (str): Name of the R2 bucket to interact with.
        """
        self.logger = logger
        self.account_id = account_id
        self.access_key = access_key
        self.secret_key = secret_key
        self.bucket_name = bucket_name
        self.endpoint_url = f"https://{account_id}.r2.cloudflarestorage.com"

        # Initialize an empty client holder for this thread if it doesn't exist
        if not hasattr(self._local_storage, "client"):
            self._local_storage.client = None

    def _create_client(self):
        """Creates a new S3 client for interacting with Cloudflare R2."""
        try:
            boto3, config_cls, botocore_exceptions = _require_boto3()
            self.logger.info(
                "Creating S3 client for bucket '%s' at '%s'.",
                self.bucket_name,
                self.endpoint_url,
            )
            client = boto3.client(
                "s3",
                region_name="auto",
                endpoint_url=self.endpoint_url,
                aws_access_key_id=self.access_key,
                aws_secret_access_key=self.secret_key,
                config=config_cls(signature_version="s3v4"),
            )
            self.logger.info("S3 client created successfully.")
            return client
        except (
            botocore_exceptions.BotoCoreError,
            botocore_exceptions.ClientError,
        ) as e:  # type: ignore[attr-defined]
            # boto3/botocore-specific client errors
            self.logger.error("Failed to create S3 client: %s", e)
            return None

    def get_client(self):
        """
        Returns the S3 client instance for the current thread.
        If the client doesn't exist, it creates a new one.
        """
        if self._local_storage.client is None:
            self._local_storage.client = self._create_client()
        return self._local_storage.client
