from .delete import delete_collection as delete_collection


def create_collection(client, collection_name: str, schema: dict) -> dict:
    """
    Create a new collection in Typesense.

    Args:
    - client: The Typesense client instance.
    - collection_name: The name of the collection.
    - schema: Schema of the collection as a dictionary.

    Returns:
    - dict: The created collection details.
    """
    try:
        return client.collections.create(schema)
    except Exception as e:
        return {"error": f"Failed to create collection '{collection_name}': {str(e)}"}
