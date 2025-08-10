from __future__ import annotations

import json

try:
    import redis  # type: ignore[import-not-found]
except ModuleNotFoundError as exc:  # pragma: no cover - optional at lint time
    redis = None  # type: ignore[assignment]

from utils.logger import setup_logger

logger = setup_logger(__name__)


def connect_to_redis(
    host: str = "localhost",
    port: int = 6379,
    username: str = "default",
    password: str = "password",
    db: int = 0,
    decode_responses: bool = True,
    ssl: bool = True,
    ssl_cert_reqs=None,
):
    """Establish a connection to the Redis server (sync)."""
    try:
        if redis is None:  # type: ignore[truthy-bool]
            raise RuntimeError(
                "The 'redis' package is required. Install with 'uv add redis' or 'pip install redis'."
            )
        logger.debug("Connecting to Redis with host=%s, port=%s, db=%s", host, port, db)
        client = redis.Redis(  # type: ignore[call-arg]
            host=host,
            port=port,
            username=username,
            password=password,
            db=db,
            decode_responses=decode_responses,
            ssl=ssl,
            ssl_cert_reqs=ssl_cert_reqs,
        )
        client.ping()
        logger.info("Connected to Redis!")
        return client
    except Exception:
        logger.error("Could not connect to Redis server.")
        raise


def set_value(client, key, value, expiration=None):
    """Set a key-value pair in Redis with optional expiration (in seconds)."""
    try:
        if expiration:
            client.setex(key, expiration, value)
        else:
            client.set(key, value)
        logger.debug("Set key '%s' with value of type %s", key, type(value).__name__)
    except Exception as e:
        logger.error("Error setting key '%s': %s", key, e)
        raise


def get_value(client, key):
    """Get the value of a given key from Redis."""
    try:
        value = client.get(key)
        if value is None:
            logger.debug("Key '%s' does not exist.", key)
            return None
        logger.debug("Got value for key '%s'", key)
        return value
    except Exception as e:
        logger.error("Error getting key '%s': %s", key, e)
        raise


def set_json(client, key, data):
    """Set a JSON object as a value in Redis (using RedisJSON if available)."""
    try:
        json_data = json.dumps(data)
        if hasattr(client, "json"):
            client.json().set(key, "$", json_data)
        else:
            client.set(key, json_data)
        logger.debug("Set JSON for key '%s'", key)
    except Exception as e:  # noqa: BLE001
        logger.error("Error serializing and setting JSON for key '%s': %s", key, e)
        raise


def get_json(client, key):
    """Get and deserialize JSON object stored in Redis (RedisJSON preferred)."""
    try:
        if hasattr(client, "json"):
            json_data = client.json().get(key, "$")
            return json_data
        raw = client.get(key)
        return json.loads(raw) if raw else None
    except Exception as e:  # noqa: BLE001
        logger.error("Error deserializing JSON for key '%s': %s", key, e)
        raise


def delete_key(client, key):
    """Delete a key from Redis."""
    try:
        result = client.delete(key)
        if result:
            logger.info("Key '%s' deleted successfully.", key)
        else:
            logger.warning("Key '%s' not found for deletion.", key)
    except Exception as e:
        logger.error("Error deleting key '%s': %s", key, e)
        raise
