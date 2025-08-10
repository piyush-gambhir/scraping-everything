import argparse
import json

from utils.logger import setup_logger
from utils.redis import connect_to_redis


logger = setup_logger(__name__)


def fetch_and_delete_from_redis(redis_client, pattern: str, batch_size: int) -> list:
    keys_fetched = []
    cursor = 0
    while True:
        cursor, keys = redis_client.scan(cursor=cursor, match=pattern, count=batch_size)
        if not keys:
            break

        pipeline = redis_client.pipeline()
        for key in keys:
            pipeline.json().get(key, "$")
        results = pipeline.execute()

        for key, data in zip(keys, results):
            if data:
                try:
                    data_json = json.loads(data[0])
                    keys_fetched.append((key, data_json))
                    logger.info("Fetched key: %s", key)
                except json.JSONDecodeError as je:
                    logger.error("JSON decode error for key %s: %s", key, je)

        if cursor == 0 or len(keys_fetched) >= batch_size:
            break

    if keys_fetched:
        delete_pipeline = redis_client.pipeline()
        for key, _ in keys_fetched:
            delete_pipeline.delete(key)
        delete_pipeline.execute()

    return keys_fetched


def main():
    parser = argparse.ArgumentParser(
        description="Fetch and delete entries from Redis matching a pattern"
    )
    parser.add_argument("--host", default="localhost")
    parser.add_argument("--port", type=int, default=6379)
    parser.add_argument("--username", default="default")
    parser.add_argument("--password", default="password")
    parser.add_argument("--db", type=int, default=0)
    parser.add_argument("--pattern", default="batch_process:*")
    parser.add_argument("--batch-size", type=int, default=100)
    parser.add_argument("--output", default="fetched_data.jsonl")

    args = parser.parse_args()

    client = connect_to_redis(
        host=args.host,
        port=args.port,
        username=args.username,
        password=args.password,
        db=args.db,
    )

    entries = fetch_and_delete_from_redis(
        client, pattern=args.pattern, batch_size=args.batch_size
    )

    with open(args.output, "a", encoding="utf-8") as jsonl_file:
        for _, data in entries:
            jsonl_file.write(json.dumps(data) + "\n")

    logger.info("Processed %d entries. Output written to %s", len(entries), args.output)


if __name__ == "__main__":
    main()
