import asyncio
import os
import json
from typing import List

from utils.llm_providers.openai_provider import OpenAIProvider
from utils.llm_providers.anthropic_provider import AnthropicProvider
from utils.llm_providers.google_provider import GoogleProvider
from utils.llm_providers.base import LLMRequest
from utils.mongo._async.mongo_client_manager import MongoClientManager


async def run_openai_batch():
    api = os.getenv("OPENAI_API_KEY")
    if not api:
        print("OPENAI_API_KEY not set, skipping OpenAI batch test")
        return
    provider = OpenAIProvider(api)
    reqs: List[LLMRequest] = [
        LLMRequest(
            prompt="Say hello from OpenAI batch test.", max_tokens=50, json_mode=False
        )
    ]
    results = await provider.generate_batch(reqs)
    return {"provider": "openai", "results": [r.model_dump() for r in results]}


async def run_anthropic_batch():
    api = os.getenv("ANTHROPIC_API_KEY")
    if not api:
        print("ANTHROPIC_API_KEY not set, skipping Anthropic batch test")
        return
    provider = AnthropicProvider(api)
    reqs: List[LLMRequest] = [
        LLMRequest(
            prompt="Say hello from Anthropic batch test.",
            max_tokens=50,
            json_mode=False,
        )
    ]
    results = await provider.generate_batch(reqs)
    return {"provider": "anthropic", "results": [r.model_dump() for r in results]}


async def run_gemini_batch():
    api = os.getenv("GOOGLE_API_KEY")
    if not api:
        print("GOOGLE_API_KEY not set, skipping Gemini batch test")
        return
    provider = GoogleProvider(api)
    reqs: List[LLMRequest] = [
        LLMRequest(
            prompt="Say hello from Gemini batch test.", max_tokens=50, json_mode=False
        )
    ]
    results = await provider.generate_batch(reqs)
    return {"provider": "google", "results": [r.model_dump() for r in results]}


async def main():
    tasks = [run_openai_batch(), run_anthropic_batch(), run_gemini_batch()]
    results = []
    for coro in tasks:
        try:
            res = await coro
            if res:
                results.append(res)
        except Exception as e:
            results.append({"error": str(e)})

    # Store audit in Mongo
    manager = MongoClientManager(os.getenv("MONGO_DB_URI"), os.getenv("MONGO_DB_NAME"))
    _, db = await manager.get_client_and_db()
    await db["provider_batch_audit"].insert_one({"results": results})
    print(json.dumps(results, indent=2))


if __name__ == "__main__":
    asyncio.run(main())
