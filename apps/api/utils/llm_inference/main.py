import argparse
import os
from openai import OpenAI
import uvicorn
from utils.llm_inference.openai.batch import (
    prepare_batch_data,
    upload_batch_file,
    create_batch,
    check_batch_status,
    get_batch_results,
)
from utils.llm_inference.openai.chat import (
    create_chat_completion,
    create_streaming_chat_completion,
)
from utils.llm_inference.openai.audio import (
    create_speech,
    create_transcription,
)
from utils.llm_inference.openai.webhooks import app


def main():
    """Main function to run the application."""
    parser = argparse.ArgumentParser(description="OpenAI API CLI")
    parser.add_argument(
        "action",
        choices=["create", "status", "results", "webhook", "chat", "tts", "stt"],
    )
    parser.add_argument("--batch-id", help="The ID of the batch job.")
    parser.add_argument("--file-path", help="The path to the data file.")
    parser.add_argument(
        "--endpoint",
        default="/v1/chat/completions",
        help="The API endpoint to use for the batch job.",
    )
    parser.add_argument("--model", default="gpt-3.5-turbo", help="The model to use.")
    parser.add_argument("--prompt", help="The prompt for the chat completion.")
    parser.add_argument(
        "--stream", action="store_true", help="Enable streaming for chat completions."
    )
    parser.add_argument(
        "--voice", default="alloy", help="The voice to use for text-to-speech."
    )
    parser.add_argument("--input-text", help="The text to convert to speech.")
    parser.add_argument("--output-file-path", help="The path to save the audio file.")

    args = parser.parse_args()

    client = OpenAI(api_key=os.environ.get("OPENAI_API_KEY"))

    if args.action == "create":
        if not args.file_path:
            print("Error: --file-path is required for the 'create' action.")
            return

        # Prepare the batch data
        # This is a placeholder. You should replace this with your actual data.
        requests = [
            {
                "custom_id": "request-1",
                "method": "POST",
                "url": "/v1/chat/completions",
                "body": {
                    "model": "gpt-3.5-turbo",
                    "messages": [
                        {"role": "system", "content": "You are a helpful assistant."},
                        {"role": "user", "content": "Hello world!"},
                    ],
                },
            },
            {
                "custom_id": "request-2",
                "method": "POST",
                "url": "/v1/chat/completions",
                "body": {
                    "model": "gpt-3.5-turbo",
                    "messages": [
                        {"role": "system", "content": "You are a helpful assistant."},
                        {"role": "user", "content": "What is the capital of France?"},
                    ],
                },
            },
        ]
        prepare_batch_data(requests)

        # Upload the batch file
        batch_file_id = upload_batch_file(client, "batch_input.jsonl")
        print(f"Batch file uploaded with ID: {batch_file_id}")

        # Create the batch job
        batch = create_batch(client, batch_file_id, args.endpoint)
        print(f"Batch job created with ID: {batch.id}")

    elif args.action == "status":
        if not args.batch_id:
            print("Error: --batch-id is required for the 'status' action.")
            return
        status = check_batch_status(client, args.batch_id)
        print(f"Batch job status: {status.status}")

    elif args.action == "results":
        if not args.batch_id:
            print("Error: --batch-id is required for the 'results' action.")
            return
        results = get_batch_results(client, args.batch_id)
        if results:
            print(f"Batch job results:\n{results.read().decode('utf-8')}")
        else:
            print("Batch job is not yet complete.")

    elif args.action == "webhook":
        uvicorn.run(app, host="0.0.0.0", port=8000)

    elif args.action == "chat":
        if not args.prompt:
            print("Error: --prompt is required for the 'chat' action.")
            return

        messages = [
            {"role": "system", "content": "You are a helpful assistant."},
            {"role": "user", "content": args.prompt},
        ]

        if args.stream:
            create_streaming_chat_completion(client, args.model, messages)
        else:
            completion = create_chat_completion(client, args.model, messages)
            print(completion.choices[0].message.content)

    elif args.action == "tts":
        if not args.input_text or not args.output_file_path:
            print(
                "Error: --input-text and --output-file-path are required for the 'tts' action."
            )
            return
        create_speech(
            client, "tts-1", args.voice, args.input_text, args.output_file_path
        )
        print(f"Speech saved to {args.output_file_path}")

    elif args.action == "stt":
        if not args.file_path:
            print("Error: --file-path is required for the 'stt' action.")
            return
        transcription = create_transcription(client, "whisper-1", args.file_path)
        print(f"Transcription: {transcription}")


if __name__ == "__main__":
    main()
