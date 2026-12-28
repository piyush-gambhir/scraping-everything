from __future__ import annotations

from typing import List, Tuple


async def ensure_indexes(collection, indexes: List[Tuple[str, int]]):
    """Ensure multiple indexes exist on a collection (async)."""
    for field, direction in indexes:
        await collection.create_index([(field, direction)])


async def create_index(collection, field, order=1):
    """Create an index on the given field."""
    return await collection.create_index([(field, order)])


async def list_indexes(collection):
    """List all indexes in the collection."""
    return [index async for index in collection.list_indexes()]


async def drop_index(collection, index_name):
    """Drop an index by name."""
    await collection.drop_index(index_name)


async def drop_all_indexes(collection):
    """Drop all indexes in the collection."""
    await collection.drop_indexes()
