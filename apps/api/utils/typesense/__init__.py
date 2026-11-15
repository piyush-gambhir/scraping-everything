from utils.typesense.client.initialize import initialize_typesense_client
from utils.typesense.collection.export import export_typesense_collection


client = initialize_typesense_client()

collection_name = 'movies'
output_filename = 'exported_data.json'

export_typesense_collection(client, collection_name, output_filename)
