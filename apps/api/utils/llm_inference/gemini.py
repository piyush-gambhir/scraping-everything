from __future__ import annotations

import os
import google.generativeai as genai


async def gemini_chat(
    prompt: str, model: str = "gemini-1.5-flash", api_key: str | None = None
) -> str:
    api_key = api_key or os.getenv("GOOGLE_API_KEY")
    if not api_key:
        raise ValueError("Missing GOOGLE_API_KEY")
    genai.configure(api_key=api_key)
    m = genai.GenerativeModel(model)
    resp = await m.generate_content_async(prompt)
    return resp.text or ""
