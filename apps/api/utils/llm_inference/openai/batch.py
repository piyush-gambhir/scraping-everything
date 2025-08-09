
import json
import os
from openai import OpenAI


def prepare_batch_data(requests):
    """Prepares a batch data file for OpenAI API."""
    with open("batch_input.jsonl", "w") as f:
        for req in requests:
            json_string = json.dumps(req)
            f.write(json_string + "\n")


def upload_batch_file(client: OpenAI, file_path: str):
    """Uploads a batch file to OpenAI."""
    with open(file_path, "rb") as f:
        batch_file = client.files.create(file=f, purpose="batch")
    return batch_file.id


def create_batch(client: OpenAI, file_id: str, endpoint: str):
    """Creates a new batch job."""
    return client.batches.create(
        input_file_id=file_id,
        endpoint=endpoint,
        completion_window="24h",
    )


def check_batch_status(client: OpenAI, batch_id: str):
    """Checks the status of a batch job."""
    return client.batches.retrieve(batch_id)


def get_batch_results(client: OpenAI, batch_id: str):
    """Gets the results of a completed batch job."""
    batch = client.batches.retrieve(batch_id)
    if batch.status == "completed":
        return client.files.content(batch.output_file_id)
    return None
