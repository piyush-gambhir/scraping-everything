from __future__ import annotations

import re


def sanitize_filename_from_url(url: str, max_len: int = 100) -> str:
    clean = re.sub(r"^https?://", "", url)
    clean = re.sub(r'[<>:"/\\|?*]', "_", clean)
    clean = re.sub(r"_+", "_", clean)
    if len(clean) > max_len:
        clean = clean[:max_len]
    return clean.strip("_")
