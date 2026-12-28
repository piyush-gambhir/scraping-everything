"""Deprecated module: use utils.ollama.embedding instead."""

from .embedding import embed_text, embed_text_batch

__all__ = ["embed_text", "embed_text_batch"]
