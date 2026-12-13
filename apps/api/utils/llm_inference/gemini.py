from __future__ import annotations

import os
from google import genai


async def gemini_chat(
    prompt: str, model: str = "gemini-1.5-flash", api_key: str | None = None
) -> str:
    api_key = api_key or os.getenv("GOOGLE_API_KEY")
    if not api_key:
        raise ValueError("Missing GOOGLE_API_KEY")
    client = genai.Client(api_key=api_key)
    resp = await client.aio.models.generate_content(model=model, contents=prompt)
    return resp.text or ""
