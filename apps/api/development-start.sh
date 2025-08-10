#!/usr/bin/env bash
set -euo pipefail

# Start the FastAPI server (development) using uv and the platform app
# --app-dir ensures src/ is on sys.path
uv run uvicorn scraping_platform.main:app \
  --host 0.0.0.0 \
  --port 8000 \
  --reload \
  --app-dir ./src


