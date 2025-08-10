from typing import Optional, List, Dict, Any
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy import select, update, delete, func, and_, or_
from sqlalchemy.orm import selectinload
from datetime import datetime, timedelta
import hashlib
import json

from .models import Job, ExtractionResult, Schema, Metric, ApiKey, CacheEntry
from ..models.extraction import BatchExtractionJob, ExtractionResult as ExtractionResultModel


class JobRepository:
    def __init__(self, session: AsyncSession):
        self.session = session
    
    async def create_job(self, job_data: BatchExtractionJob) -> Job:
        """Create a new job"""
        db_job = Job(
            id=job_data.id,
            name=job_data.name,
            status=job_data.status.value,
            request_data=job_data.request.dict(),
            total_urls=job_data.total_urls,
            completed_urls=job_data.completed_urls,
            failed_urls=job_data.failed_urls,
            total_cost=job_data.total_cost,
            total_tokens=job_data.total_tokens
        )
        
        self.session.add(db_job)
        await self.session.flush()
        return db_job
    
    async def get_job(self, job_id: str) -> Optional[Job]:
        """Get job by ID"""
        result = await self.session.execute(
            select(Job).where(Job.id == job_id)
        )
        return result.scalar_one_or_none()
    
    async def update_job(self, job_id: str, updates: Dict[str, Any]) -> Optional[Job]:
        """Update job"""
        await self.session.execute(
            update(Job).where(Job.id == job_id).values(**updates)
        )
        return await self.get_job(job_id)
    
    async def list_jobs(
        self, 
        limit: int = 50, 
        offset: int = 0, 
        status: Optional[str] = None
    ) -> List[Job]:
        """List jobs with filtering"""
        query = select(Job).order_by(Job.created_at.desc())
        
        if status:
            query = query.where(Job.status == status)
        
        query = query.offset(offset).limit(limit)
        
        result = await self.session.execute(query)
        return result.scalars().all()
    
    async def get_job_with_results(self, job_id: str) -> Optional[Job]:
        """Get job with extraction results"""
        result = await self.session.execute(
            select(Job)
            .options(selectinload(Job.extraction_results))
            .where(Job.id == job_id)
        )
        return result.scalar_one_or_none()
    
    async def delete_old_jobs(self, days: int = 30) -> int:
        """Delete jobs older than specified days"""
        cutoff_date = datetime.utcnow() - timedelta(days=days)
        
        result = await self.session.execute(
            delete(Job).where(Job.created_at < cutoff_date)
        )
        
        return result.rowcount


class ExtractionResultRepository:
    def __init__(self, session: AsyncSession):
        self.session = session
    
    async def create_result(self, result_data: ExtractionResultModel, job_id: Optional[str] = None) -> ExtractionResult:
        """Create extraction result"""
        db_result = ExtractionResult(
            job_id=job_id,
            url=result_data.url,
            status=result_data.status.value,
            data=result_data.data,
            raw_content=result_data.raw_content,
            metadata=result_data.metadata,
            error_message=result_data.error_message,
            provider_used=result_data.provider_used,
            model_used=result_data.model_used,
            tokens_used=result_data.tokens_used,
            cost_estimate=result_data.cost_estimate,
            processing_time=result_data.processing_time,
            confidence_score=result_data.confidence_score,
            validation_errors=result_data.validation_errors,
            completed_at=result_data.completed_at
        )
        
        self.session.add(db_result)
        await self.session.flush()
        return db_result
    
    async def get_results_by_job(self, job_id: str) -> List[ExtractionResult]:
        """Get all results for a job"""
        result = await self.session.execute(
            select(ExtractionResult)
            .where(ExtractionResult.job_id == job_id)
            .order_by(ExtractionResult.created_at)
        )
        return result.scalars().all()
    
    async def get_provider_stats(self) -> List[Dict[str, Any]]:
        """Get provider performance statistics"""
        result = await self.session.execute(
            select(
                ExtractionResult.provider_used,
                func.count().label('total_requests'),
                func.sum(func.case((ExtractionResult.status == 'completed', 1), else_=0)).label('successful_requests'),
                func.sum(func.case((ExtractionResult.status == 'failed', 1), else_=0)).label('failed_requests'),
                func.avg(ExtractionResult.processing_time).label('avg_processing_time'),
                func.sum(ExtractionResult.tokens_used).label('total_tokens'),
                func.sum(ExtractionResult.cost_estimate).label('total_cost')
            )
            .where(ExtractionResult.provider_used.isnot(None))
            .group_by(ExtractionResult.provider_used)
        )
        
        return [dict(row._mapping) for row in result]


class SchemaRepository:
    def __init__(self, session: AsyncSession):
        self.session = session
    
    async def create_schema(self, name: str, description: str, schema_data: Dict[str, Any]) -> Schema:
        """Create new schema"""
        db_schema = Schema(
            name=name,
            description=description,
            schema_data=schema_data
        )
        
        self.session.add(db_schema)
        await self.session.flush()
        return db_schema
    
    async def get_schema(self, name: str) -> Optional[Schema]:
        """Get schema by name"""
        result = await self.session.execute(
            select(Schema).where(and_(Schema.name == name, Schema.is_active == True))
        )
        return result.scalar_one_or_none()
    
    async def list_schemas(self, active_only: bool = True) -> List[Schema]:
        """List all schemas"""
        query = select(Schema).order_by(Schema.created_at.desc())
        
        if active_only:
            query = query.where(Schema.is_active == True)
        
        result = await self.session.execute(query)
        return result.scalars().all()
    
    async def increment_usage(self, schema_id: str):
        """Increment schema usage count"""
        await self.session.execute(
            update(Schema)
            .where(Schema.id == schema_id)
            .values(usage_count=Schema.usage_count + 1)
        )


class MetricRepository:
    def __init__(self, session: AsyncSession):
        self.session = session
    
    async def record_metric(self, name: str, value: float, labels: Dict[str, Any] = None):
        """Record a metric"""
        metric = Metric(
            metric_name=name,
            metric_value=value,
            labels=labels or {}
        )
        
        self.session.add(metric)
        await self.session.flush()
    
    async def get_metrics(
        self, 
        name: str, 
        start_time: Optional[datetime] = None,
        end_time: Optional[datetime] = None
    ) -> List[Metric]:
        """Get metrics by name and time range"""
        query = select(Metric).where(Metric.metric_name == name)
        
        if start_time:
            query = query.where(Metric.timestamp >= start_time)
        
        if end_time:
            query = query.where(Metric.timestamp <= end_time)
        
        query = query.order_by(Metric.timestamp.desc())
        
        result = await self.session.execute(query)
        return result.scalars().all()
    
    async def cleanup_old_metrics(self, days: int = 30) -> int:
        """Clean up old metrics"""
        cutoff_date = datetime.utcnow() - timedelta(days=days)
        
        result = await self.session.execute(
            delete(Metric).where(Metric.timestamp < cutoff_date)
        )
        
        return result.rowcount


class ApiKeyRepository:
    def __init__(self, session: AsyncSession):
        self.session = session
    
    async def create_api_key(self, key_hash: str, name: str, description: str = None) -> ApiKey:
        """Create new API key"""
        api_key = ApiKey(
            key_hash=key_hash,
            name=name,
            description=description
        )
        
        self.session.add(api_key)
        await self.session.flush()
        return api_key
    
    async def get_api_key(self, key_hash: str) -> Optional[ApiKey]:
        """Get API key by hash"""
        result = await self.session.execute(
            select(ApiKey).where(
                and_(
                    ApiKey.key_hash == key_hash,
                    ApiKey.is_active == True,
                    or_(
                        ApiKey.expires_at.is_(None),
                        ApiKey.expires_at > datetime.utcnow()
                    )
                )
            )
        )
        return result.scalar_one_or_none()
    
    async def update_usage(self, key_hash: str):
        """Update API key usage"""
        await self.session.execute(
            update(ApiKey)
            .where(ApiKey.key_hash == key_hash)
            .values(
                usage_count=ApiKey.usage_count + 1,
                last_used=datetime.utcnow()
            )
        )


class CacheRepository:
    def __init__(self, session: AsyncSession):
        self.session = session
    
    def _generate_cache_key(self, url: str, schema_data: Dict[str, Any]) -> str:
        """Generate cache key"""
        content = f"{url}:{json.dumps(schema_data, sort_keys=True)}"
        return hashlib.sha256(content.encode()).hexdigest()
    
    def _generate_schema_hash(self, schema_data: Dict[str, Any]) -> str:
        """Generate schema hash"""
        return hashlib.sha256(json.dumps(schema_data, sort_keys=True).encode()).hexdigest()
    
    async def get_cached_result(self, url: str, schema_data: Dict[str, Any]) -> Optional[CacheEntry]:
        """Get cached result"""
        cache_key = self._generate_cache_key(url, schema_data)
        
        result = await self.session.execute(
            select(CacheEntry).where(
                and_(
                    CacheEntry.cache_key == cache_key,
                    CacheEntry.expires_at > datetime.utcnow()
                )
            )
        )
        
        cache_entry = result.scalar_one_or_none()
        if cache_entry:
            # Increment hit count
            await self.session.execute(
                update(CacheEntry)
                .where(CacheEntry.id == cache_entry.id)
                .values(hit_count=CacheEntry.hit_count + 1)
            )
        
        return cache_entry
    
    async def cache_result(
        self, 
        url: str, 
        schema_data: Dict[str, Any], 
        result_data: Dict[str, Any],
        ttl_hours: int = 24
    ) -> CacheEntry:
        """Cache extraction result"""
        cache_key = self._generate_cache_key(url, schema_data)
        schema_hash = self._generate_schema_hash(schema_data)
        expires_at = datetime.utcnow() + timedelta(hours=ttl_hours)
        
        # Delete existing cache entry if exists
        await self.session.execute(
            delete(CacheEntry).where(CacheEntry.cache_key == cache_key)
        )
        
        cache_entry = CacheEntry(
            cache_key=cache_key,
            url=url,
            schema_hash=schema_hash,
            result_data=result_data,
            expires_at=expires_at
        )
        
        self.session.add(cache_entry)
        await self.session.flush()
        return cache_entry
    
    async def cleanup_expired_cache(self) -> int:
        """Clean up expired cache entries"""
        result = await self.session.execute(
            delete(CacheEntry).where(CacheEntry.expires_at <= datetime.utcnow())
        )
        
        return result.rowcount
    
    async def get_cache_stats(self) -> Dict[str, Any]:
        """Get cache statistics"""
        result = await self.session.execute(
            select(
                func.count().label('total_entries'),
                func.sum(CacheEntry.hit_count).label('total_hits'),
                func.avg(CacheEntry.hit_count).label('avg_hits_per_entry')
            )
        )
        
        stats = dict(result.first()._mapping)
        
        # Get expired entries count
        expired_result = await self.session.execute(
            select(func.count()).where(CacheEntry.expires_at <= datetime.utcnow())
        )
        
        stats['expired_entries'] = expired_result.scalar()
        
        return stats