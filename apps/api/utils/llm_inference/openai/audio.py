
from openai import OpenAI


def create_speech(client: OpenAI, model: str, voice: str, input_text: str, output_file_path: str):
    """Generates speech from text and saves it to a file."""
    response = client.audio.speech.create(
        model=model,
        voice=voice,
        input=input_text
    )
    response.stream_to_file(output_file_path)


def create_transcription(client: OpenAI, model: str, file_path: str):
    """Transcribes audio from a file."""
    with open(file_path, "rb") as audio_file:
        transcription = client.audio.transcriptions.create(
            model=model,
            file=audio_file
        )
    return transcription.text
