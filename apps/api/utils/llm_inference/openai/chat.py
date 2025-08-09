
from openai import OpenAI


def create_chat_completion(client: OpenAI, model: str, messages: list):
    """Creates a chat completion."""
    return client.chat.completions.create(
        model=model,
        messages=messages,
    )


def create_streaming_chat_completion(client: OpenAI, model: str, messages: list):
    """Creates a streaming chat completion."""
    stream = client.chat.completions.create(
        model=model,
        messages=messages,
        stream=True,
    )
    for chunk in stream:
        print(chunk.choices[0].delta.content or "", end="")
