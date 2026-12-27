from contextlib import asynccontextmanager
from datetime import UTC, datetime, timedelta
from unittest.mock import AsyncMock, Mock

import pytest
from fastapi import HTTPException
from fastapi.security import HTTPAuthorizationCredentials
from sqlalchemy import create_engine, select
from sqlalchemy.orm import Session

from utils.auth import api_key
from utils.database.models import ApiKey


@pytest.mark.asyncio
@pytest.mark.parametrize("state", ["active", "future", "expired", "disabled", "missing"])
async def test_verify_and_count_in_one_statement(monkeypatch, state):
    engine = create_engine("sqlite://")
    ApiKey.__table__.create(engine)
    credentials = HTTPAuthorizationCredentials(scheme="Bearer", credentials="sp_test")
    now = datetime.now(UTC).replace(tzinfo=None)
    expiry = {"future": now + timedelta(days=1), "expired": now - timedelta(days=1)}

    with Session(engine) as session:
        if state != "missing":
            session.add(ApiKey(
                name="example",
                key_hash=api_key.hash_api_key(credentials.credentials),
                is_active=state != "disabled",
                expires_at=expiry.get(state),
                usage_count=7,
            ))
            session.flush()

        execute = AsyncMock(side_effect=session.execute)

        @asynccontextmanager
        async def get_session():
            yield Mock(execute=execute)

        monkeypatch.setattr(api_key, "get_async_session", get_session)
        logger = Mock()
        monkeypatch.setattr(api_key, "logger", logger)

        if state in ("active", "future"):
            assert await api_key.verify_api_key(credentials) == "example"
            logger.info.assert_called_once_with("API key verified", key_name="example", usage_count=8)
            count, last_used = session.execute(select(ApiKey.usage_count, ApiKey.last_used)).one()
            assert count == 8
            assert last_used is not None
        else:
            with pytest.raises(HTTPException) as exc:
                await api_key.verify_api_key(credentials)
            assert exc.value.status_code == 401
            logger.info.assert_not_called()
            if state != "missing":
                assert session.execute(select(ApiKey.usage_count, ApiKey.last_used)).one() == (7, None)

        execute.assert_awaited_once()
