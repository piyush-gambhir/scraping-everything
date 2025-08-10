"""Compatibility shim for legacy imports.

This module forwards imports to the new package layout under `utils.redis`.
It intentionally avoids top-level re-import to prevent circular import warnings
from some linters. Prefer importing from `utils.redis` directly.
"""

from utils.redis._sync import client as _sync_client  # type: ignore

connect_to_redis = _sync_client.connect_to_redis  # noqa: F401
set_value = _sync_client.set_value  # noqa: F401
get_value = _sync_client.get_value  # noqa: F401
set_json = _sync_client.set_json  # noqa: F401
get_json = _sync_client.get_json  # noqa: F401
delete_key = _sync_client.delete_key  # noqa: F401
