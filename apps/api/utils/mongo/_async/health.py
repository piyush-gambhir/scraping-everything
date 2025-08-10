from __future__ import annotations

from typing import Dict, Any


async def ping(db) -> Dict[str, Any]:
    """Ping the database; returns {'ok': True} on success."""
    result = await db.command("ping")
    return {"ok": bool(result.get("ok"))}
