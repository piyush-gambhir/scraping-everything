from pymongo import InsertOne, UpdateOne, DeleteOne
import os

from utils.mongo._async.mongo_client_manager import MongoClientManager
from utils.logger import setup_logger

logger = setup_logger(__name__)

# Read Mongo configuration from environment to avoid coupling with legacy app config
MONGO_DB_URI = os.getenv("MONGO_DB_URI") or os.getenv("MONGO_URI")
MONGO_DB_NAME = os.getenv("MONGO_DB_NAME") or os.getenv("MONGO_DB")

mongo_client_manager = MongoClientManager(MONGO_DB_URI, MONGO_DB_NAME)


async def find_document(db=None, collection_name=None, query=None):
    """
    Find a single document that matches the query in the collection.

    Args:
        db: MongoDB database instance. If not provided, uses default client.
        db: MongoDB database instance. If not provided, uses default client.
        collection_name: Name of the collection.
        query: Dictionary representing the query filter.

    Returns:
        The found document or None.
    """

    if db is None:
        _, db = await mongo_client_manager.get_client_and_db()
    collection = db[collection_name]
    document = await collection.find_one(query)
    return document


async def find_all_documents(db=None, collection_name=None, query=None):
    """
    Find all documents that match the query in the collection. If no query is provided, all documents are returned.

    Args:
        db: MongoDB database instance. If not provided, uses default client.
        db: MongoDB database instance. If not provided, uses default client.
        collection_name: Name of the collection.
        query: Dictionary representing the query filter (optional).

    Returns:
        List of documents.
    """

    if db is None:
        _, db = await mongo_client_manager.get_client_and_db()
    collection = db[collection_name]
    cursor = collection.find(query or {})
    return await cursor.to_list(length=None)


async def insert_document(db=None, collection_name=None, document=None):
    """
    Inserts a single document into the specified collection.

    Args:
        db: MongoDB database instance. If not provided, uses default client.
        db: MongoDB database instance. If not provided, uses default client.
        collection_name: Name of the collection.
        document: Dictionary representing the document to insert.

    Returns:
        Inserted document ID.
    """

    if db is None:
        _, db = await mongo_client_manager.get_client_and_db()
    collection = db[collection_name]
    result = await collection.insert_one(document)
    return result.inserted_id


async def update_document(
    db=None, collection_name=None, filter_query=None, update_data=None, upsert=False
):
    """
    Updates a single document in the collection based on a filter query.

    Args:
        db: MongoDB database instance. If not provided, uses default client.
        db: MongoDB database instance. If not provided, uses default client.
        collection_name: Name of the collection.
        filter_query: Dictionary representing the filter for selecting the document.
        update_data: Dictionary representing the fields to update.
        upsert: If True, creates a new document if no document matches the filter.

    Returns:
        The updated document.
    """

    if db is None:
        _, db = await mongo_client_manager.get_client_and_db()
    collection = db[collection_name]

    existing_doc = await collection.find_one(filter_query)

    if existing_doc:
        result = await collection.update_one(
            filter_query, {"$set": update_data}, upsert=False
        )
        logger.debug(result)
        updated_doc = await collection.find_one(filter_query)
        return updated_doc
    elif upsert:
        result = await collection.insert_one(update_data)
        logger.debug(result)
        return update_data
    else:
        return None


async def delete_document(db=None, collection_name=None, filter_query=None):
    """
    Deletes a single document from the collection based on a filter query.

    Args:
        db: MongoDB database instance. If not provided, uses default client.
        db: MongoDB database instance. If not provided, uses default client.
        collection_name: Name of the collection.
        filter_query: Dictionary representing the filter for selecting the document.

    Returns:
        Count of deleted documents.
    """

    if db is None:
        _, db = await mongo_client_manager.get_client_and_db()
    collection = db[collection_name]
    result = await collection.delete_one(filter_query)
    return result.deleted_count


async def bulk_insert(db=None, collection_name=None, docs=None):
    """
    Bulk insert multiple documents.

    Args:
        db: MongoDB database instance. If not provided, uses default client.
        db: MongoDB database instance. If not provided, uses default client.
        collection_name: Name of the collection.
        docs: List of documents to insert.

    Returns:
        BulkWriteResult object.
    """
    if db is None:
        _, db = await mongo_client_manager.get_client_and_db()
    collection = db[collection_name]
    operations = [InsertOne(doc) for doc in docs]
    result = await collection.bulk_write(operations)
    return result


async def bulk_update(db=None, collection_name=None, updates=None):
    """
    Bulk update multiple documents. Expects a list of tuples (filter, update).

    Args:
        db: MongoDB database instance. If not provided, uses default client.
        db: MongoDB database instance. If not provided, uses default client.
        collection_name: Name of the collection.
        updates: List of tuples (filter, update).

    Returns:
        BulkWriteResult object.
    """
    if db is None:
        _, db = await mongo_client_manager.get_client_and_db()
    collection = db[collection_name]
    operations = [UpdateOne(filter, update) for filter, update in updates]
    result = await collection.bulk_write(operations)
    return result


async def bulk_delete(db=None, collection_name=None, filters=None):
    """
    Bulk delete multiple documents.

    Args:
        db: MongoDB database instance. If not provided, uses default client.
        db: MongoDB database instance. If not provided, uses default client.
        collection_name: Name of the collection.
        filters: List of filter queries.

    Returns:
        BulkWriteResult object.
    """

    if db is None:
        _, db = await mongo_client_manager.get_client_and_db()
    collection = db[collection_name]
    operations = [DeleteOne(filter) for filter in filters]
    result = await collection.bulk_write(operations)
    return result
