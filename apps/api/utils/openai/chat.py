from openai import OpenAI
import os


def get_chat_completion(
    messages: list[dict],
    model: str = "gpt-4o-mini",
    response_format: dict = None,
    temperature: float = 0.7,
) -> str:
    """
    Helper function to get a chat completion from OpenAI's API.

    Args:
        prompt (str): The prompt to send to the API
        model (str): The model to use, defaults to "gpt-4"

    Returns:
        str: The completion text from the API response
    """
    client = OpenAI(api_key=os.getenv("OPENAI_API_KEY"))
    completion = client.chat.completions.create(
        model=model,
        messages=messages,
        response_format=response_format,
        temperature=temperature,
    )
    return completion.choices[0].message.content
