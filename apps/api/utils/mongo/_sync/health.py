from __future__ import annotations

from typing import Dict, Any


def ping(db) -> Dict[str, Any]:
    """Ping the database; returns {'ok': True} on success."""
    result = db.command("ping")
    return {"ok": bool(result.get("ok"))}
