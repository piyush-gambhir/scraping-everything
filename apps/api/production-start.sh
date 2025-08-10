#!/usr/bin/env bash
set -euo pipefail

# Run the platform app in production using uv
uv run uvicorn scraping_platform.main:app \
  --host 0.0.0.0 \
  --port 8000 \
  --workers ${API_WORKERS:-4}


