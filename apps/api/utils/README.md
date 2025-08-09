
# LLM Inference Utilities

This repository contains a set of utilities for working with LLM inference APIs, starting with OpenAI.

## OpenAI Batch Processing

This tool provides a command-line interface for creating and managing OpenAI batch jobs.

### Prerequisites

- Python 3.8+
- An OpenAI API key
- An OpenAI webhook secret (for the webhook functionality)

### Installation

1. **Clone the repository:**

   ```bash
   git clone https://github.com/your-username/llm-inference-utils.git
   cd llm-inference-utils
   ```

2. **Create a virtual environment and install the dependencies:**

   ```bash
   uv venv
   uv pip install -r requirements.txt
   ```

3. **Set your environment variables:**

   ```bash
   export OPENAI_API_KEY="your-api-key"
   export OPENAI_WEBHOOK_SECRET="your-webhook-secret"
   ```

### Usage

```bash
python -m llm_inference_utils.main <action> [options]
```

**Actions:**

- `create`: Create a new batch job.
- `status`: Check the status of a batch job.
- `results`: Get the results of a completed batch job.
- `webhook`: Start a webhook server to listen for OpenAI notifications.
- `chat`: Create a chat completion.
- `tts`: Generate speech from text.
- `stt`: Transcribe speech from an audio file.

**Options:**

- `--batch-id`: The ID of the batch job.
- `--file-path`: The path to the data file.
- `--endpoint`: The API endpoint to use for the batch job (default: `/v1/chat/completions`).
- `--model`: The model to use (default: `gpt-3.5-turbo` for chat, `tts-1` for speech, `whisper-1` for transcription).
- `--prompt`: The prompt for the chat completion.
- `--stream`: Enable streaming for chat completions.
- `--voice`: The voice to use for text-to-speech (default: `alloy`).
- `--input-text`: The text to convert to speech.
- `--output-file-path`: The path to save the audio file.

### Example

1. **Create a batch job:**

   ```bash
   python -m llm_inference_utils.main create --file-path batch_input.jsonl
   ```

2. **Check the status of the batch job:**

   ```bash
   python -m llm_inference_utils.main status --batch-id <batch-id>
   ```

3. **Get the results of the batch job:**

   ```bash
   python -m llm_inference_utils.main results --batch-id <batch-id>
   ```

4. **Start the webhook server:**

   ```bash
   python -m llm_inference_utils.main webhook
   ```

5. **Create a chat completion:**

   ```bash
   python -m llm_inference_utils.main chat --prompt "Hello, world!"
   ```

6. **Create a streaming chat completion:**

   ```bash
   python -m llm_inference_utils.main chat --prompt "Tell me a story." --stream
   ```

7. **Generate speech from text:**

   ```bash
   python -m llm_inference_utils.main tts --input-text "Hello, this is a test." --output-file-path test.mp3
   ```

8. **Transcribe speech from an audio file:**

   ```bash
   python -m llm_inference_utils.main stt --file-path test.mp3
   ```
