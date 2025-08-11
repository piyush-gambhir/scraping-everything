import asyncio
import os
import pytest

from utils.mongo._async import crud as mongo_crud


@pytest.mark.asyncio
async def test_mongo_insert_find_delete(event_loop):
    # Ensure default connection works if env not set
    collection = "unittest_collection"
    doc = {"_id": "test-id", "x": 1}

    inserted_id = await mongo_crud.insert_document(
        collection_name=collection, document=doc
    )
    assert inserted_id is not None

    found = await mongo_crud.find_document(
        collection_name=collection, query={"_id": "test-id"}
    )
    assert found is not None
    assert found.get("x") == 1

    deleted = await mongo_crud.delete_document(
        collection_name=collection, filter_query={"_id": "test-id"}
    )
    assert deleted == 1
