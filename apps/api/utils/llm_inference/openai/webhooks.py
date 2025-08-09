
import hmac
import hashlib
import os
from fastapi import FastAPI, Request, HTTPException

app = FastAPI()

# It is recommended to set this as an environment variable.
WEBHOOK_SECRET = os.environ.get("OPENAI_WEBHOOK_SECRET")

@app.post("/webhook")
async def webhook(request: Request):
    """Handles incoming webhooks from OpenAI."""
    if not WEBHOOK_SECRET:
        raise HTTPException(status_code=500, detail="Webhook secret not configured.")

    # Get the signature from the headers
    signature = request.headers.get("openai-signature")
    if not signature:
        raise HTTPException(status_code=400, detail="Missing OpenAI signature.")

    # Get the request body
    body = await request.body()

    # Validate the signature
    expected_signature = hmac.new(
        WEBHOOK_SECRET.encode(),
        body,
        hashlib.sha256
    ).hexdigest()

    if not hmac.compare_digest(expected_signature, signature):
        raise HTTPException(status_code=400, detail="Invalid OpenAI signature.")

    # Process the webhook payload
    payload = await request.json()
    print(f"Received webhook: {payload}")

    # Add your custom logic here to handle the webhook event

    return {"status": "success"}
