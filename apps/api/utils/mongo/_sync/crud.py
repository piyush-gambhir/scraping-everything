from __future__ import annotations

from typing import List, Tuple
from pymongo import InsertOne, UpdateOne, DeleteOne


def find_document(db=None, collection_name=None, query=None):
    collection = db[collection_name]
    return collection.find_one(query)


def find_all_documents(db=None, collection_name=None, query=None):
    collection = db[collection_name]
    return list(collection.find(query or {}))


def insert_document(db=None, collection_name=None, document=None):
    collection = db[collection_name]
    result = collection.insert_one(document)
    return result.inserted_id


def update_document(
    db=None, collection_name=None, filter_query=None, update_data=None, upsert=False
):
    collection = db[collection_name]
    existing_doc = collection.find_one(filter_query)
    if existing_doc:
        collection.update_one(filter_query, {"$set": update_data}, upsert=False)
        return collection.find_one(filter_query)
    elif upsert:
        collection.insert_one(update_data)
        return update_data
    else:
        return None


def delete_document(db=None, collection_name=None, filter_query=None):
    collection = db[collection_name]
    result = collection.delete_one(filter_query)
    return result.deleted_count


def bulk_insert(db=None, collection_name=None, docs: List[dict] | None = None):
    collection = db[collection_name]
    operations = [InsertOne(doc) for doc in (docs or [])]
    return collection.bulk_write(operations)


def bulk_update(
    db=None, collection_name=None, updates: List[Tuple[dict, dict]] | None = None
):
    collection = db[collection_name]
    operations = [UpdateOne(filter, update) for filter, update in (updates or [])]
    return collection.bulk_write(operations)


def bulk_delete(db=None, collection_name=None, filters: List[dict] | None = None):
    collection = db[collection_name]
    operations = [DeleteOne(filter) for filter in (filters or [])]
    return collection.bulk_write(operations)
