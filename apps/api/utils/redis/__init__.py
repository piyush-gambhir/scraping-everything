from __future__ import annotations

from utils.redis._sync.client import (
    connect_to_redis,
    set_value,
    get_value,
    set_json,
    get_json,
    delete_key,
)

__all__ = [
    # sync
    "connect_to_redis",
    "set_value",
    "get_value",
    "set_json",
    "get_json",
    "delete_key",
]

# Try to expose async variants if redis.asyncio is available
try:
    from utils.redis._async.client import (
        aconnect_to_redis,
        aset_value,
        aget_value,
        aset_json,
        aget_json,
        adelete_key,
    )
    __all__.extend(
        [
            "aconnect_to_redis",
            "aset_value",
            "aget_value",
            "aset_json",
            "aget_json",
            "adelete_key",
        ]
    )
except Exception:  # pragma: no cover - optional redis.asyncio at runtime
    pass


