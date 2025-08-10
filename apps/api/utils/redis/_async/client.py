from __future__ import annotations

import json

from utils.logger import setup_logger

logger = setup_logger(__name__)


def _require_asyncio_redis():
    try:
        import redis.asyncio as redis  # type: ignore[import-not-found]
    except ModuleNotFoundError as exc:
        raise RuntimeError(
            "redis>=4.2 is required for async helpers (redis.asyncio). Install with 'pip install redis'"
        ) from exc
    return redis


async def aconnect_to_redis(
    host: str = "localhost",
    port: int = 6379,
    username: str = "default",
    password: str = "password",
    db: int = 0,
    decode_responses: bool = True,
    ssl: bool = True,
    ssl_cert_reqs=None,
):
    """Establish an async connection to the Redis server."""
    redis = _require_asyncio_redis()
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
    await client.ping()
    logger.info("Connected to Redis (async)!")
    return client


async def aset_value(client, key, value, expiration=None):
    if expiration:
        await client.setex(key, expiration, value)
    else:
        await client.set(key, value)
    logger.debug("[async] Set key '%s'", key)


async def aget_value(client, key):
    value = await client.get(key)
    if value is None:
        logger.debug("[async] Key '%s' missing", key)
        return None
    return value


async def aset_json(client, key, data):
    json_data = json.dumps(data)
    if hasattr(client, "json"):
        await client.json().set(key, "$", json_data)
    else:
        await client.set(key, json_data)
    logger.debug("[async] Set JSON for '%s'", key)


async def aget_json(client, key):
    if hasattr(client, "json"):
        return await client.json().get(key, "$")
    raw = await client.get(key)
    return json.loads(raw) if raw else None


async def adelete_key(client, key):
    result = await client.delete(key)
    if result:
        logger.info("[async] Deleted key '%s'", key)
    else:
        logger.warning("[async] Key '%s' not found for deletion", key)


