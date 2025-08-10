from __future__ import annotations

from typing import List
import importlib


def _require_ollama():
    try:
        return importlib.import_module("ollama")
    except ModuleNotFoundError as exc:
        raise RuntimeError(
            "The 'ollama' package is required for embedding. Install it via 'pip install ollama'"
        ) from exc


def embed_text(model_name: str, input_text: str):
    """Create an embedding for a single input string using the specified model."""
    ollama = _require_ollama()
    return ollama.embed(model=model_name, input=input_text)


def embed_text_batch(model_name: str, input_texts: List[str]):
    """Create embeddings for a batch of input strings using the specified model."""
    ollama = _require_ollama()
    return ollama.embed(model=model_name, input=input_texts)
