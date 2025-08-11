import asyncio
import os
from typing import Dict, Any, List

from utils.core.extraction_engine import ExtractionEngine
from utils.models.extraction import ExtractionRequest
from utils.models.schema import ExtractionSchema, ExtractionField, FieldType
from utils.mongo._async import crud as mongo_crud


def build_test_schema() -> ExtractionSchema:
    return ExtractionSchema(
        name="test_schema",
        description="Extracts basic fields for testing",
        fields=[
            ExtractionField(
                name="title",
                type=FieldType.STRING,
                description="Page title",
                required=False,
            ),
            ExtractionField(
                name="content",
                type=FieldType.STRING,
                description="Main content",
                required=False,
            ),
        ],
    )


async def run_test(urls: List[str]):
    engine = ExtractionEngine()
    schema = build_test_schema()

    request = ExtractionRequest(
        urls=urls,
        schema=schema.dict(),
        preferred_provider="openai",
        use_provider_bulk=True,
        bulk_min_urls=2,
        include_metadata=True,
        enable_compression=True,
    )

    results = await engine.extract_batch(request)

    # Store results in MongoDB
    docs = []
    for r in results:
        docs.append(
            {
                "id": r.id,
                "url": r.url,
                "status": r.status.value,
                "data": r.data,
                "metadata": r.metadata,
                "provider": r.provider_used,
                "model": r.model_used,
                "tokens_used": r.tokens_used,
                "cost_estimate": r.cost_estimate,
                "processing_time": r.processing_time,
                "error_message": r.error_message,
            }
        )

    if docs:
        await mongo_crud.bulk_insert(collection_name="batch_results", docs=docs)

    # Print brief summary
    ok = sum(1 for r in results if r.status.value == "completed")
    fail = len(results) - ok
    print(f"Batch completed: {ok} ok, {fail} failed")


if __name__ == "__main__":
    # Example static URLs; adjust as needed
    test_urls = [
        "https://example.com",
        "https://httpbin.org/html",
    ]
    asyncio.run(run_test(test_urls))
