import hashlib
import secrets
from typing import Optional, Tuple
from fastapi import HTTPException, Security, Depends
from fastapi.security import HTTPBearer, HTTPAuthorizationCredentials
import structlog

from ..database.connection import get_async_session
from ..database.repositories import ApiKeyRepository

logger = structlog.get_logger()

security = HTTPBearer(auto_error=False)


def generate_api_key() -> Tuple[str, str]:
    """Generate a new API key and its hash"""
    # Generate a secure random API key (32 bytes = 64 hex chars)
    api_key = f"sp_{secrets.token_urlsafe(32)}"
    
    # Create hash for storage
    key_hash = hashlib.sha256(api_key.encode()).hexdigest()
    
    return api_key, key_hash


def hash_api_key(api_key: str) -> str:
    """Hash an API key for storage/comparison"""
    return hashlib.sha256(api_key.encode()).hexdigest()


async def verify_api_key(
    credentials: Optional[HTTPAuthorizationCredentials] = Security(security)
) -> Optional[str]:
    """Verify API key from Authorization header"""
    
    # If no credentials provided, allow access (for development)
    if not credentials:
        return None
    
    if not credentials.credentials.startswith("sp_"):
        raise HTTPException(
            status_code=401,
            detail="Invalid API key format"
        )
    
    key_hash = hash_api_key(credentials.credentials)
    
    async with get_async_session() as session:
        api_key_repo = ApiKeyRepository(session)
        
        api_key_record = await api_key_repo.get_api_key(key_hash)
        
        if not api_key_record:
            raise HTTPException(
                status_code=401,
                detail="Invalid or expired API key"
            )
        
        # Update usage statistics
        await api_key_repo.update_usage(key_hash)
        
        logger.info("API key verified", 
                   key_name=api_key_record.name,
                   usage_count=api_key_record.usage_count + 1)
        
        return api_key_record.name


async def require_api_key(api_key: Optional[str] = Depends(verify_api_key)) -> str:
    """Require valid API key for endpoint access"""
    if api_key is None:
        raise HTTPException(
            status_code=401,
            detail="API key required"
        )
    return api_key


# Optional API key dependency (allows access without key for development)
async def optional_api_key(
    credentials: Optional[HTTPAuthorizationCredentials] = Security(security)
) -> Optional[str]:
    """Optional API key verification - doesn't raise error if missing"""
    try:
        return await verify_api_key(credentials)
    except HTTPException:
        return None