"""Deprecated module: use utils.ollama.embedding instead."""


# Re-export lazily to avoid unused import warnings in linters
def embed_text(*args, **kwargs):  # noqa: D401
    from .embedding import embed_text as _embed_text

    return _embed_text(*args, **kwargs)


def embed_text_batch(*args, **kwargs):  # noqa: D401
    from .embedding import embed_text_batch as _embed_text_batch

    return _embed_text_batch(*args, **kwargs)
