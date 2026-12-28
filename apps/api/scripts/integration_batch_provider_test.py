import asyncio
import os
import json

from utils.llm_providers.openai_provider import OpenAIProvider
from utils.llm_providers.anthropic_provider import AnthropicProvider
from utils.llm_providers.google_provider import GoogleProvider
from utils.llm_providers.base import LLMRequest
from utils.mongo._async.mongo_client_manager import MongoClientManager


async def run_batch(name, label, provider_type):
    key = name.upper() + "_API_KEY"
    api = os.getenv(key)
    if not api:
        print(f"{key} not set, skipping {label} batch test")
        return
    request = LLMRequest(
        prompt=f"Say hello from {label} batch test.", max_tokens=50, json_mode=False
    )
    results = await provider_type(api).generate_batch([request])
    return {"provider": name, "results": [r.model_dump() for r in results]}


async def main():
    tasks = [
        run_batch("openai", "OpenAI", OpenAIProvider),
        run_batch("anthropic", "Anthropic", AnthropicProvider),
        run_batch("google", "Gemini", GoogleProvider),
    ]
    results = []
    for coro in tasks:
        try:
            res = await coro
            if res:
                results.append(res)
        except Exception as e:
            results.append({"error": str(e)})

    manager = MongoClientManager(os.getenv("MONGO_DB_URI"), os.getenv("MONGO_DB_NAME"))
    _, db = await manager.get_client_and_db()
    await db["provider_batch_audit"].insert_one({"results": results})
    print(json.dumps(results, indent=2))


if __name__ == "__main__":
    asyncio.run(main())
