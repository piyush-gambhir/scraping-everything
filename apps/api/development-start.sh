#!/usr/bin/env bash
set -euo pipefail

# Start the FastAPI server (development) using uv and the merged app
uv run uvicorn app.main:app \
  --host 0.0.0.0 \
  --port 8000 \
  --reload


