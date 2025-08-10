from __future__ import annotations

import os
from typing import Optional, Dict


def is_development_environment() -> bool:
    env = (os.getenv("ENVIRONMENT") or os.getenv("APP_ENV") or "").lower()
    return env in {"development", "dev", "local"}


def resolve_region(override_region: Optional[str] = None) -> Optional[str]:
    return override_region or os.getenv("AWS_REGION") or os.getenv("AWS_DEFAULT_REGION")


def resolve_credentials(
    override_access_key_id: Optional[str] = None,
    override_secret_access_key: Optional[str] = None,
) -> Dict[str, Optional[str]]:
    return {
        "aws_access_key_id": override_access_key_id or os.getenv("AWS_ACCESS_KEY_ID"),
        "aws_secret_access_key": override_secret_access_key
        or os.getenv("AWS_SECRET_ACCESS_KEY"),
    }


def build_client_kwargs(
    _service_name: str,
    region: Optional[str] = None,
    access_key_id: Optional[str] = None,
    secret_access_key: Optional[str] = None,
) -> Dict:
    """Compose kwargs for boto/aioboto client creation."""
    kwargs: Dict[str, Optional[str]] = {}
    resolved_region = resolve_region(region)
    if resolved_region:
        kwargs["region_name"] = resolved_region

    creds = resolve_credentials(access_key_id, secret_access_key)
    if creds["aws_access_key_id"] and creds["aws_secret_access_key"]:
        kwargs.update(creds)
    return kwargs


def s3_object_url(bucket: str, key: str, region: Optional[str]) -> str:
    region_part = f".{region}" if region else ""
    return f"https://{bucket}.s3{region_part}.amazonaws.com/{key}"
