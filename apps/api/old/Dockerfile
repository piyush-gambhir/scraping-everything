FROM mcr.microsoft.com/playwright/python:v1.49.0-jammy AS builder

ENV POETRY_VERSION=1.8.4 \
    POETRY_VIRTUALENVS_IN_PROJECT=true \
    POETRY_NO_INTERACTION=1

RUN apt-get update && apt-get install -y \
    libssl-dev \
    && rm -rf /var/lib/apt/lists/*

RUN pip install --no-cache poetry=="$POETRY_VERSION"

WORKDIR /app

COPY pyproject.toml ./

RUN poetry install --only main --no-root
RUN apt install ffmpeg -y
RUN rm -rf /root/.cache

COPY . /app

FROM mcr.microsoft.com/playwright/python:v1.49.0-jammy AS final

ENV PATH="/app/.venv/bin:$PATH" 

COPY --from=builder /app /app

WORKDIR /app

EXPOSE 8001

CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8001"]
