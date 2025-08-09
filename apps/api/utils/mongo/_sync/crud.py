from pymongo import InsertOne, UpdateOne, DeleteOne

from utils.logger import setup_logger

logger = setup_logger(__name__)


def find_document(collection, query):
    """
    Find a single document that matches the query in the collection.

    :param collection: MongoDB collection object
    :param query: Dictionary representing the query filter
    :return: The found document or None
    """
    return collection.find_one(query)


def find_all_documents(collection, query=None):
    """
    Find all documents that match the query in the collection. If no query is provided, all documents are returned.

    :param collection: MongoDB collection object
    :param query: Dictionary representing the query filter (optional)
    :return: Cursor to the documents found
    """
    if query is None:
        query = {}
    return collection.find(query)


def insert_document(collection, document):
    """
    Inserts a single document into the specified collection.

    :param collection: MongoDB collection object
    :param document: Dictionary representing the document to insert
    :return: Inserted document ID
    """
    insert_result = collection.insert_one(document)
    return insert_result.inserted_id


def update_document(collection, filter_query, update_data):
    """
    Updates a single document in the collection based on a filter query.

    :param collection: MongoDB collection object
    :param filter_query: Dictionary representing the filter for selecting the document
    :param update_data: Dictionary representing the fields to update
    :return: Matched count and modified count
    """
    update_result = collection.update_one(filter_query, {"$set": update_data})
    return update_result.matched_count, update_result.modified_count


def delete_document(collection, filter_query):
    """
    Deletes a single document from the collection based on a filter query.

    :param collection: MongoDB collection object
    :param filter_query: Dictionary representing the filter for selecting the document
    :return: Count of deleted documents
    """
    delete_result = collection.delete_one(filter_query)
    return delete_result.deleted_count


def bulk_insert(collection, docs):
    """Bulk insert multiple documents."""
    operations = [InsertOne(doc) for doc in docs]
    return collection.bulk_write(operations)


def bulk_update(collection, updates):
    """Bulk update multiple documents. Expects a list of tuples (filter, update)."""
    operations = [UpdateOne(filter, update) for filter, update in updates]
    return collection.bulk_write(operations)


def bulk_delete(collection, filters):
    """Bulk delete multiple documents."""
    operations = [DeleteOne(filter) for filter in filters]
    return collection.bulk_write(operations)
