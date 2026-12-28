from openai import OpenAI


def upload_file_for_batch(file_path: str):
    with open(file_path, "rb") as file:
        batch_input_file = OpenAI().files.create(file=file, purpose="batch")
    return batch_input_file


def create_batch_request(batch_input_file_id: str):
    batch_request = OpenAI().batches.create(
        input_file_id=batch_input_file_id,
        endpoint="/v1/chat/completions",
        completion_window="24h",
    )
    return batch_request
