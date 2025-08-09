import json
import hashlib
from typing import Optional, Dict, Any
from datetime import datetime, timedelta
import aioredis
import structlog

from ..config import settings
from ..models.extraction import ExtractionResult

logger = structlog.get_logger()


class CacheManager:
    """Manages caching for web scraping results"""
    
    def __init__(self):
        self.redis: Optional[aioredis.Redis] = None
        self.cache_prefix = "scraping:cache"
        self.default_ttl = settings.cache_ttl
        self._initialized = False
    
    async def _initialize(self):
        """Initialize Redis connection"""
        if self._initialized:
            return
        
        try:
            self.redis = await aioredis.from_url(settings.redis_url)
            self._initialized = True
            logger.info("Cache manager initialized")
        except Exception as e:
            logger.error("Failed to initialize cache manager", error=str(e))
            raise
    
    def _generate_cache_key(self, url: str, schema: Dict[str, Any]) -> str:
        """Generate cache key from URL and schema"""
        # Create a deterministic hash of the URL and schema
        content = f"{url}:{json.dumps(schema, sort_keys=True)}"
        hash_object = hashlib.sha256(content.encode())
        return f"{self.cache_prefix}:{hash_object.hexdigest()}"
    
    async def get(self, url: str, schema: Dict[str, Any]) -> Optional[ExtractionResult]:
        """Get cached extraction result"""
        if not settings.enable_caching:
            return None
        
        await self._initialize()
        
        try:
            cache_key = self._generate_cache_key(url, schema)
            cached_data = await self.redis.get(cache_key)
            
            if cached_data:
                result_dict = json.loads(cached_data)
                
                # Check if cache entry is still valid
                created_at = datetime.fromisoformat(result_dict.get('created_at', ''))
                if datetime.utcnow() - created_at > timedelta(seconds=self.default_ttl):
                    # Cache expired, remove it
                    await self.redis.delete(cache_key)
                    return None
                
                logger.info("Cache hit", url=url, cache_key=cache_key)
                return ExtractionResult(**result_dict)
            
            return None
            
        except Exception as e:
            logger.error("Cache get failed", url=url, error=str(e))
            return None
    
    async def set(self, url: str, schema: Dict[str, Any], result: ExtractionResult, ttl: Optional[int] = None):
        """Cache extraction result"""
        if not settings.enable_caching:
            return
        
        await self._initialize()
        
        try:
            cache_key = self._generate_cache_key(url, schema)
            cache_ttl = ttl or self.default_ttl
            
            # Only cache successful results
            if result.success and result.data:
                result_dict = result.dict()
                await self.redis.setex(
                    cache_key,
                    cache_ttl,
                    json.dumps(result_dict, default=str)
                )
                
                logger.info("Cache set", url=url, cache_key=cache_key, ttl=cache_ttl)
            
        except Exception as e:
            logger.error("Cache set failed", url=url, error=str(e))
    
    async def invalidate(self, url: str, schema: Dict[str, Any]):
        """Invalidate cached result for specific URL and schema"""
        await self._initialize()
        
        try:
            cache_key = self._generate_cache_key(url, schema)
            await self.redis.delete(cache_key)
            logger.info("Cache invalidated", url=url, cache_key=cache_key)
            
        except Exception as e:
            logger.error("Cache invalidation failed", url=url, error=str(e))
    
    async def invalidate_url(self, url: str):
        """Invalidate all cached results for a URL (all schemas)"""
        await self._initialize()
        
        try:
            # Find all cache keys that contain this URL
            url_hash = hashlib.sha256(url.encode()).hexdigest()[:16]  # Partial match
            pattern = f"{self.cache_prefix}:*{url_hash}*"
            
            keys = await self.redis.keys(pattern)
            if keys:
                await self.redis.delete(*keys)
                logger.info("URL cache invalidated", url=url, keys_count=len(keys))
            
        except Exception as e:
            logger.error("URL cache invalidation failed", url=url, error=str(e))
    
    async def clear_expired(self):
        """Remove expired cache entries"""
        await self._initialize()
        
        try:
            pattern = f"{self.cache_prefix}:*"
            keys = await self.redis.keys(pattern)
            
            expired_count = 0
            for key in keys:
                ttl = await self.redis.ttl(key)
                if ttl == -1:  # Key exists but has no expiration
                    # Check if the data is actually expired based on created_at
                    cached_data = await self.redis.get(key)
                    if cached_data:
                        try:
                            result_dict = json.loads(cached_data)
                            created_at = datetime.fromisoformat(result_dict.get('created_at', ''))
                            if datetime.utcnow() - created_at > timedelta(seconds=self.default_ttl):
                                await self.redis.delete(key)
                                expired_count += 1
                        except:
                            # If we can't parse the data, delete it
                            await self.redis.delete(key)
                            expired_count += 1
            
            if expired_count > 0:
                logger.info("Expired cache entries removed", count=expired_count)
            
        except Exception as e:
            logger.error("Failed to clear expired cache", error=str(e))
    
    async def get_cache_stats(self) -> Dict[str, Any]:
        """Get cache statistics"""
        await self._initialize()
        
        try:
            pattern = f"{self.cache_prefix}:*"
            keys = await self.redis.keys(pattern)
            
            total_entries = len(keys)
            total_size = 0
            expired_entries = 0
            
            for key in keys:
                # Get memory usage for this key
                size = await self.redis.memory_usage(key)
                if size:
                    total_size += size
                
                # Check if expired
                ttl = await self.redis.ttl(key)
                if ttl == -2:  # Key doesn't exist (expired and removed)
                    expired_entries += 1
            
            return {
                "total_entries": total_entries,
                "total_size_bytes": total_size,
                "expired_entries": expired_entries,
                "hit_rate": await self._calculate_hit_rate(),
                "default_ttl": self.default_ttl
            }
            
        except Exception as e:
            logger.error("Failed to get cache stats", error=str(e))
            return {}
    
    async def _calculate_hit_rate(self) -> float:
        """Calculate cache hit rate from Redis info"""
        try:
            info = await self.redis.info("stats")
            hits = info.get("keyspace_hits", 0)
            misses = info.get("keyspace_misses", 0)
            
            if hits + misses == 0:
                return 0.0
            
            return hits / (hits + misses)
            
        except Exception as e:
            logger.error("Failed to calculate hit rate", error=str(e))
            return 0.0
    
    async def warm_cache(self, urls: list, schema: Dict[str, Any]):
        """Pre-warm cache with common URLs and schema combinations"""
        # This could be used to proactively cache popular content
        logger.info("Cache warming not implemented yet", urls_count=len(urls))
        pass
    
    async def cleanup(self):
        """Clean up cache resources"""
        if self.redis:
            await self.redis.close()
            self._initialized = False
            logger.info("Cache manager cleaned up")