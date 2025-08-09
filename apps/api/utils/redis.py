import redis
import json
from utils.logger import setup_logger

logger = setup_logger(__name__)


def connect_to_redis(
    host="localhost",
    port=6379,
    username="default",
    password="password",
    db=0,
    decode_responses=True,
    ssl=True,
    ssl_cert_reqs=None,
):
    """Establish a connection to the Redis server."""
    try:
        logger.debug(f"Connecting to Redis with host: {host}, port: {port}, db: {db}")
        client = redis.Redis(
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
    except redis.ConnectionError:
        logger.error("Could not connect to Redis server.")
        raise


# Set a value in Redis
def set_value(client, key, value, expiration=None):
    """Set a key-value pair in Redis with optional expiration (in seconds)."""
    try:
        if expiration:
            client.setex(key, expiration, value)
        else:
            client.set(key, value)
        logger.debug(f"Set key '{key}' with value '{value}'")
    except redis.RedisError as e:
        logger.error(f"Error setting key '{key}': {e}")
        raise


# Get a value from Redis
def get_value(client, key):
    """Get the value of a given key from Redis."""
    try:
        value = client.get(key)
        if value:
            logger.debug(f"Got value for key '{key}': {value}")
            return value
        else:
            logger.warning(f"Key '{key}' does not exist.")
            return None
    except redis.RedisError as e:
        logger.error(f"Error getting key '{key}': {e}")
        raise


# Set a JSON value in Redis
def set_json(client, key, data):
    """Set a JSON object as a value in Redis."""
    try:
        json_data = json.dumps(data)
        client.json().set(key, "$", json_data)
    except Exception as e:
        logger.error(f"Error serializing and setting JSON for key '{key}': {e}")
        raise


# Get a JSON value from Redis
def get_json(client, key):
    """Get and deserialize JSON object stored in Redis."""
    try:
        json_data = client.json().get(key, "$")
        return json_data
    except Exception as e:
        logger.error(f"Error deserializing JSON for key '{key}': {e}")
        raise


def delete_key(client, key):
    """Delete a key from Redis."""
    try:
        result = client.delete(key)
        if result:
            logger.info(f"Key '{key}' deleted successfully.")
        else:
            logger.warning(f"Key '{key}' not found for deletion.")
    except redis.RedisError as e:
        logger.error(f"Error deleting key '{key}': {e}")
        raise
