import redis
import json
import time

from utils.logger import setup_logger
from utils.redis import connect_to_redis

logger = setup_logger(__name__)


def fetch_and_delete_from_redis(
    redis_client, pattern="batch_process:*", batch_size=100, cursor=0
):
    """
    Fetch keys from Redis using SCAN with pipelining to improve performance.
    After fetching, delete the keys to prevent reprocessing.
    """
    keys_fetched = []
    start_time = time.time()
    try:
        while True:
            cursor, keys = redis_client.scan(
                cursor=cursor, match=pattern, count=batch_size
            )
            if not keys:
                break

            pipeline = redis_client.pipeline()
            for key in keys:
                pipeline.json().get(key, "$")
            results = pipeline.execute()

            for key, data in zip(keys, results):
                if data:
                    try:
                        # Parse the JSON data
                        data_json = json.loads(data[0])
                        keys_fetched.append((key, data_json))
                        logger.info(f"Fetched key: {key}.")
                    except json.JSONDecodeError as je:
                        logger.error(f"JSON decode error for key {key}: {je}")

            if len(keys_fetched) >= batch_size:
                break

            if cursor == 0:
                break

        with open("fetched_data.jsonl", "a") as jsonl_file:
            for key, data in keys_fetched:
                jsonl_file.write(json.dumps(data) + "\n")

        if keys_fetched:
            delete_pipeline = redis_client.pipeline()
            for key, _ in keys_fetched:
                delete_pipeline.delete(key)
            delete_results = delete_pipeline.execute()
            deleted_count = sum(delete_results)
            logger.info(f"Deleted {deleted_count} keys from Redis.")

        elapsed_time = time.time() - start_time
        logger.info(
            f"Processed {len(keys_fetched)} keys from Redis in {elapsed_time:.2f} seconds."
        )

        return keys_fetched

    except redis.RedisError as e:
        logger.error(f"Error interacting with Redis: {e}")
        return []
    except Exception as ex:
        logger.error(f"Unexpected error: {ex}")
        return []
