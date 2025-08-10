"""Deprecated module: use utils.cloudflare.r2 instead.

This shim remains to avoid breaking existing imports.
"""

try:
    from utils.cloudflare.r2 import R2ClientManager as _R2  # type: ignore
except ImportError:  # pragma: no cover
    # Provide a helpful message if the new module is missing
    class R2ClientManager:  # type: ignore[no-redef]
        def __init__(self, *args, **kwargs):  # noqa: D401
            raise ImportError(
                "utils.cloudflare.r2 is required. Please update imports to 'utils.cloudflare.r2'."
            )
else:
    # Only define name to avoid unused import warnings
    R2ClientManager = _R2  # type: ignore[assignment]
