
import hmac
import hashlib
import os
from fastapi import FastAPI, Request, HTTPException

app = FastAPI()

WEBHOOK_SECRET = os.environ.get("OPENAI_WEBHOOK_SECRET")

@app.post("/webhook")
async def webhook(request: Request):
    """Handles incoming webhooks from OpenAI."""
    if not WEBHOOK_SECRET:
        raise HTTPException(status_code=500, detail="Webhook secret not configured.")

    signature = request.headers.get("openai-signature")
    if not signature:
        raise HTTPException(status_code=400, detail="Missing OpenAI signature.")

    body = await request.body()

    expected_signature = hmac.new(
        WEBHOOK_SECRET.encode(),
        body,
        hashlib.sha256
    ).hexdigest()

    if not hmac.compare_digest(expected_signature, signature):
        raise HTTPException(status_code=400, detail="Invalid OpenAI signature.")

    payload = await request.json()
    print(f"Received webhook: {payload}")


    return {"status": "success"}
