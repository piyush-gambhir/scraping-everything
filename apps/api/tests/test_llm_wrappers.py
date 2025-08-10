import os
import pytest

from utils.llm_inference.anthropic import anthropic_chat
from utils.llm_inference.gemini import gemini_chat
from utils.llm_inference.groq import groq_chat
from utils.llm_inference.nvidia import nim_chat


@pytest.mark.asyncio
@pytest.mark.skipif(
    not os.getenv("ANTHROPIC_API_KEY"), reason="ANTHROPIC_API_KEY not set"
)
async def test_anthropic_chat_smoke():
    resp = await anthropic_chat("Say 'pong'.")
    assert isinstance(resp, str)


@pytest.mark.asyncio
@pytest.mark.skipif(not os.getenv("GOOGLE_API_KEY"), reason="GOOGLE_API_KEY not set")
async def test_gemini_chat_smoke():
    resp = await gemini_chat("Say 'pong'.")
    assert isinstance(resp, str)


@pytest.mark.asyncio
@pytest.mark.skipif(not os.getenv("GROQ_API_KEY"), reason="GROQ_API_KEY not set")
async def test_groq_chat_smoke():
    resp = await groq_chat("Say 'pong'.")
    assert isinstance(resp, str)


@pytest.mark.asyncio
@pytest.mark.skipif(not os.getenv("NVIDIA_API_KEY"), reason="NVIDIA_API_KEY not set")
async def test_nvidia_nim_chat_smoke():
    resp = await nim_chat("Say 'pong'.")
    assert isinstance(resp, str)
