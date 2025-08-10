from __future__ import annotations

import os
from anthropic import AsyncAnthropic


async def anthropic_chat(
    prompt: str, model: str = "claude-3-5-sonnet-latest", api_key: str | None = None
) -> str:
    api_key = api_key or os.getenv("ANTHROPIC_API_KEY")
    if not api_key:
        raise ValueError("Missing ANTHROPIC_API_KEY")
    client = AsyncAnthropic(api_key=api_key)
    resp = await client.messages.create(
        model=model,
        max_tokens=1024,
        messages=[{"role": "user", "content": prompt}],
    )
    return resp.content[0].text if resp.content else ""
