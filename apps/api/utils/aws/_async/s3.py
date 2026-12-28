from utils.aws._async.boto_client_manager import BotoClientManager

from utils.logger import setup_logger
from utils.aws.common import s3_object_url

logger = setup_logger(__name__)


async def upload_file_to_s3(file_name, file_path, bucket, object_name=None):
    """
    Upload a file to an S3 bucket.

    :param file_name: The name of the file to upload.
    :param file_path: The full path to the file on the local system.
    :param bucket: The name of the S3 bucket.
    :param object_name: Optional. If not specified, file_name will be used as the object name.
    :return: The URL of the uploaded file if successful, else None.
    """

    s3_client_manager = BotoClientManager("s3")
    try:
        s3_client = await s3_client_manager.get_client()
        if not s3_client:
            logger.error("Failed to initialize S3 client.")
            return None

        object_name = object_name or file_name

        logger.info(
            f"Starting upload of '{file_name}' from '{file_path}' to bucket '{bucket}' as '{object_name}'"
        )
        await s3_client.upload_file(file_path, bucket, object_name)
        logger.info(
            f"File '{file_name}' uploaded successfully to '{bucket}/{object_name}'"
        )

        region = s3_client.meta.region_name
        return s3_object_url(bucket, object_name, region)
    except FileNotFoundError as fnf_error:
        logger.error(f"File not found: {file_path}. Error: {fnf_error}")
    except Exception as e:
        logger.error(f"Error occurred while uploading '{file_name}' to S3: {e}")
    finally:
        await s3_client_manager.close_client()

    return None


async def download_file_from_s3(bucket, object_name, file_name=None):
    """
    Download a file from an S3 bucket.

    :param bucket: The name of the S3 bucket.
    :param object_name: The name of the object to download.
    :param file_name: Optional. The name to save the file as locally. If not specified, object_name will be used.
    :return: True if successful, False otherwise.
    """
    s3_client_manager = BotoClientManager("s3")
    try:
        s3_client = await s3_client_manager.get_client()
        if not s3_client:
            logger.error("Failed to initialize S3 client.")
            return False

        if file_name is None:
            file_name = object_name

        logger.info(
            f"Starting download of '{object_name}' from bucket '{bucket}' to '{file_name}'"
        )
        await s3_client.download_file(bucket, object_name, file_name)
        logger.info(
            f"File '{object_name}' downloaded successfully from '{bucket}' to '{file_name}'"
        )
        return True
    except FileNotFoundError:
        logger.error(f"File not found: {object_name}")
        return False
    except Exception as e:
        logger.error(f"Error occurred while downloading '{object_name}' from S3: {e}")
        return False
    finally:
        await s3_client_manager.close_client()


async def list_files_in_bucket(bucket):
    """
    List files in an S3 bucket.

    :param bucket: The name of the S3 bucket.
    :return: List of file keys if successful, None otherwise.
    """
    s3_client_manager = BotoClientManager("s3")
    try:
        s3_client = await s3_client_manager.get_client()
        if not s3_client:
            logger.error("Failed to initialize S3 client.")
            return None

        logger.info(f"Listing files in bucket '{bucket}'")
        files = []
        async for page in s3_client.get_paginator("list_objects_v2").paginate(Bucket=bucket):
            files.extend(item["Key"] for item in page.get("Contents", []))
        logger.info(f"Found {len(files)} files in bucket '{bucket}'")
        return files
    except Exception as e:
        logger.error(f"Error occurred while listing files in bucket '{bucket}': {e}")
        return None
    finally:
        await s3_client_manager.close_client()
