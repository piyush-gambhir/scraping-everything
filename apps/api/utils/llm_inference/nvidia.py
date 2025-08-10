from __future__ import annotations

import os
import httpx


async def nim_chat(
    prompt: str,
    model: str = "meta/llama3-70b-instruct",
    api_key: str | None = None,
    base_url: str | None = None,
) -> str:
    api_key = api_key or os.getenv("NVIDIA_API_KEY")
    base_url = base_url or os.getenv(
        "NVIDIA_NIM_BASE_URL", "https://integrate.api.nvidia.com/v1"
    )
    if not api_key:
        raise ValueError("Missing NVIDIA_API_KEY")
    headers = {"Authorization": f"Bearer {api_key}", "Content-Type": "application/json"}
    payload = {
        "model": model,
        "messages": [
            {"role": "system", "content": "You are a helpful assistant."},
            {"role": "user", "content": prompt},
        ],
    }
    async with httpx.AsyncClient(timeout=60) as client:
        r = await client.post(
            f"{base_url}/chat/completions", headers=headers, json=payload
        )
        r.raise_for_status()
        data = r.json()
        return data["choices"][0]["message"]["content"]
