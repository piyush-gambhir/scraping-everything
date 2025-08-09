from openai import OpenAI

client = OpenAI()


def upload_file_for_batch(file_path: str):
    batch_input_file = client.files.create(file=open(file_path, "rb"), purpose="batch")
    return batch_input_file


def create_batch_request(batch_input_file_id: str):
    batch_request = client.beta.batch.create(
        batch_input_file=batch_input_file_id,
        endpoint="/v1/chat/completions",
        completion_window="24h",
    )
    return batch_request
