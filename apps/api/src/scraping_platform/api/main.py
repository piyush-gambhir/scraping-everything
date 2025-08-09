from fastapi import FastAPI, HTTPException, BackgroundTasks, Depends, Request, status
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse
from typing import List, Dict, Any, Optional
import structlog
import time

from ..config import settings
from ..models.extraction import ExtractionRequest, ExtractionResult, BatchExtractionJob, ExtractionStats
from ..models.schema import ExtractionSchema, CommonSchemas
from ..core.extraction_engine import ExtractionEngine
from ..queue.job_manager import JobManager
from ..monitoring.metrics import MetricsCollector
from ..auth.api_key import optional_api_key, require_api_key
from ..auth.rate_limiting import apply_rate_limit
from ..utils.error_handling import (
    ScrapingPlatformError, ValidationError, handle_scraping_platform_error,
    handle_http_exception, handle_general_exception, validate_extraction_request
)
from ..utils.batch_optimizer import BatchOptimizer
from ..utils.logging_config import request_logger, extraction_logger
from .dependencies import get_extraction_engine, get_job_manager, get_metrics_collector

logger = structlog.get_logger()

# Initialize FastAPI app
app = FastAPI(
    title=settings.app_name,
    version=settings.app_version,
    description="Intelligent Web Scraping Platform with Multi-LLM Integration"
)

# CORS middleware
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],  # Configure appropriately for production
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

# Add error handlers
app.add_exception_handler(ScrapingPlatformError, handle_scraping_platform_error)
app.add_exception_handler(HTTPException, handle_http_exception)
app.add_exception_handler(Exception, handle_general_exception)

# Request logging middleware
@app.middleware("http")
async def log_requests(request: Request, call_next):
    start_time = time.time()
    
    response = await call_next(request)
    
    duration = time.time() - start_time
    
    # Get API key name if present
    api_key_name = getattr(request.state, 'api_key_name', None)
    
    await request_logger.log_request(
        method=request.method,
        url=request.url,
        status_code=response.status_code,
        duration=duration,
        user_agent=request.headers.get("user-agent"),
        api_key_name=api_key_name
    )
    
    return response


@app.get("/")
async def root():
    """Root endpoint with API information"""
    return {
        "name": settings.app_name,
        "version": settings.app_version,
        "status": "running",
        "docs_url": "/docs"
    }


@app.get("/health")
async def health_check(
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine)
):
    """Health check endpoint"""
    try:
        # Check LLM providers health
        provider_health = await extraction_engine.provider_manager.health_check()
        
        return {
            "status": "healthy",
            "providers": provider_health,
            "timestamp": "now"
        }
    except Exception as e:
        logger.error("Health check failed", error=str(e))
        raise HTTPException(status_code=503, detail="Service unhealthy")


# Single URL Extraction
@app.post("/extract", response_model=ExtractionResult)
async def extract_single(
    extraction_request: Dict[str, Any],
    request: Request,
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine),
    metrics: MetricsCollector = Depends(get_metrics_collector),
    api_key_name: Optional[str] = Depends(optional_api_key)
):
    """Extract data from a single URL"""
    
    # Apply rate limiting
    await apply_rate_limit(request, api_key_name, "extraction")
    
    # Validate request
    validated_request = validate_extraction_request(extraction_request)
    request_obj = ExtractionRequest(**validated_request)
    
    if len(request_obj.urls) != 1:
        raise ValidationError("Single extraction requires exactly one URL")
    
    extraction_logger.log_extraction_start(
        job_id=request_obj.id,
        urls_count=1,
        schema_name=request_obj.schema.get('name', 'custom'),
        provider=request_obj.preferred_provider
    )
    
    result = await extraction_engine.extract_single(request_obj)
    
    # Record metrics
    metrics.record_extraction(result)
    
    extraction_logger.log_extraction_complete(
        job_id=request_obj.id,
        duration=result.processing_time,
        successful_count=1 if result.status.value == 'completed' else 0,
        failed_count=1 if result.status.value == 'failed' else 0,
        total_cost=result.cost_estimate,
        total_tokens=result.tokens_used
    )
    
    return result


# Batch URL Extraction (Async)
@app.post("/extract/batch", response_model=Dict[str, str])
async def extract_batch(
    request: ExtractionRequest,
    background_tasks: BackgroundTasks,
    job_manager: JobManager = Depends(get_job_manager)
):
    """Start batch extraction job (asynchronous)"""
    try:
        if not request.urls:
            raise HTTPException(status_code=400, detail="No URLs provided")
        
        # Create batch job
        job = BatchExtractionJob(
            request=request,
            total_urls=len(request.urls)
        )
        
        # Submit job to queue
        job_id = await job_manager.submit_job(job)
        
        return {
            "job_id": job_id,
            "status": "submitted",
            "total_urls": len(request.urls),
            "message": "Batch extraction job submitted successfully"
        }
        
    except Exception as e:
        logger.error("Batch submission failed", error=str(e))
        raise HTTPException(status_code=500, detail=str(e))


# Get Job Status
@app.get("/jobs/{job_id}", response_model=BatchExtractionJob)
async def get_job_status(
    job_id: str,
    job_manager: JobManager = Depends(get_job_manager)
):
    """Get status of a batch extraction job"""
    try:
        job = await job_manager.get_job(job_id)
        if not job:
            raise HTTPException(status_code=404, detail="Job not found")
        
        return job
        
    except HTTPException:
        raise
    except Exception as e:
        logger.error("Failed to get job status", job_id=job_id, error=str(e))
        raise HTTPException(status_code=500, detail=str(e))


# Get Job Results
@app.get("/jobs/{job_id}/results", response_model=List[ExtractionResult])
async def get_job_results(
    job_id: str,
    job_manager: JobManager = Depends(get_job_manager)
):
    """Get results from a completed batch extraction job"""
    try:
        job = await job_manager.get_job(job_id)
        if not job:
            raise HTTPException(status_code=404, detail="Job not found")
        
        return job.results
        
    except HTTPException:
        raise
    except Exception as e:
        logger.error("Failed to get job results", job_id=job_id, error=str(e))
        raise HTTPException(status_code=500, detail=str(e))


# Cancel Job
@app.delete("/jobs/{job_id}")
async def cancel_job(
    job_id: str,
    job_manager: JobManager = Depends(get_job_manager)
):
    """Cancel a running batch extraction job"""
    try:
        success = await job_manager.cancel_job(job_id)
        if not success:
            raise HTTPException(status_code=404, detail="Job not found or cannot be cancelled")
        
        return {"message": "Job cancelled successfully"}
        
    except HTTPException:
        raise
    except Exception as e:
        logger.error("Failed to cancel job", job_id=job_id, error=str(e))
        raise HTTPException(status_code=500, detail=str(e))


# Schema Management
@app.post("/schemas/validate")
async def validate_schema(schema: ExtractionSchema):
    """Validate an extraction schema"""
    try:
        # Convert to JSON schema to validate structure
        json_schema = schema.to_json_schema()
        
        return {
            "valid": True,
            "schema": schema,
            "json_schema": json_schema,
            "llm_prompt": schema.to_llm_prompt()
        }
        
    except Exception as e:
        logger.error("Schema validation failed", error=str(e))
        raise HTTPException(status_code=400, detail=f"Invalid schema: {str(e)}")


@app.get("/schemas/templates", response_model=Dict[str, ExtractionSchema])
async def get_schema_templates():
    """Get predefined schema templates"""
    return {
        "ecommerce_product": CommonSchemas.ecommerce_product(),
        "news_article": CommonSchemas.news_article(),
        "job_listing": CommonSchemas.job_listing()
    }


# Statistics and Monitoring
@app.get("/stats", response_model=ExtractionStats)
async def get_statistics(
    metrics: MetricsCollector = Depends(get_metrics_collector)
):
    """Get platform usage statistics"""
    return metrics.get_stats()


@app.get("/stats/providers")
async def get_provider_stats(
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine)
):
    """Get LLM provider statistics"""
    return extraction_engine.provider_manager.get_provider_stats()


# List Jobs
@app.get("/jobs", response_model=List[Dict[str, Any]])
async def list_jobs(
    limit: int = 50,
    offset: int = 0,
    status: Optional[str] = None,
    job_manager: JobManager = Depends(get_job_manager)
):
    """List batch extraction jobs"""
    try:
        jobs = await job_manager.list_jobs(limit=limit, offset=offset, status=status)
        return jobs
        
    except Exception as e:
        logger.error("Failed to list jobs", error=str(e))
        raise HTTPException(status_code=500, detail=str(e))


# Bulk Operations
@app.post("/extract/bulk")
async def extract_bulk_urls(
    urls: List[str],
    schema: ExtractionSchema,
    background_tasks: BackgroundTasks,
    job_manager: JobManager = Depends(get_job_manager)
):
    """Simplified bulk extraction endpoint"""
    try:
        if not urls:
            raise HTTPException(status_code=400, detail="No URLs provided")
        
        # Create extraction request
        request = ExtractionRequest(
            urls=urls,
            schema=schema.dict(),
            mode="batch"
        )
        
        # Create and submit job
        job = BatchExtractionJob(
            request=request,
            total_urls=len(urls)
        )
        
        job_id = await job_manager.submit_job(job)
        
        return {
            "job_id": job_id,
            "status": "submitted",
            "total_urls": len(urls)
        }
        
    except Exception as e:
        logger.error("Bulk extraction failed", error=str(e))
        raise HTTPException(status_code=500, detail=str(e))


# Enhanced API endpoints

# Batch optimization endpoint
@app.post("/extract/optimize")
async def optimize_batch(
    optimization_request: Dict[str, Any],
    request: Request,
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine),
    api_key_name: Optional[str] = Depends(optional_api_key)
):
    """Get optimization recommendations for batch processing"""
    
    await apply_rate_limit(request, api_key_name, "optimization")
    
    validated_request = validate_extraction_request(optimization_request)
    
    optimizer = BatchOptimizer(extraction_engine.provider_manager)
    
    plan = optimizer.create_processing_plan(
        urls=validated_request['urls'],
        schema=validated_request['schema'],
        strategy=optimization_request.get('strategy', 'balanced')
    )
    
    return plan


# API key management endpoints
@app.post("/admin/api-keys")
async def create_api_key(
    key_request: Dict[str, str],
    api_key_name: str = Depends(require_api_key)  # Requires admin API key
):
    """Create new API key"""
    from ..auth.api_key import generate_api_key
    from ..database.connection import get_async_session
    from ..database.repositories import ApiKeyRepository
    
    api_key, key_hash = generate_api_key()
    
    async with get_async_session() as session:
        api_key_repo = ApiKeyRepository(session)
        
        await api_key_repo.create_api_key(
            key_hash=key_hash,
            name=key_request.get('name', 'Generated Key'),
            description=key_request.get('description', '')
        )
    
    return {
        "api_key": api_key,
        "name": key_request.get('name', 'Generated Key'),
        "message": "API key created successfully. Store it securely - it won't be shown again."
    }


# Enhanced error statistics
@app.get("/admin/errors")
async def get_error_statistics(
    api_key_name: str = Depends(require_api_key)
):
    """Get error statistics and recent errors"""
    from ..utils.error_handling import error_tracker
    
    return error_tracker.get_error_stats()


# Rate limit information
@app.get("/rate-limit")
async def get_rate_limit_info(
    request: Request,
    api_key_name: Optional[str] = Depends(optional_api_key)
):
    """Get current rate limit status"""
    from ..auth.rate_limiting import rate_limiter
    
    return rate_limiter.get_rate_limit_info(request, api_key_name)


# Cache management
@app.get("/admin/cache/stats")
async def get_cache_statistics(
    api_key_name: str = Depends(require_api_key)
):
    """Get cache statistics"""
    from ..database.connection import get_async_session
    from ..database.repositories import CacheRepository
    
    async with get_async_session() as session:
        cache_repo = CacheRepository(session)
        stats = await cache_repo.get_cache_stats()
    
    return stats


@app.delete("/admin/cache/cleanup")
async def cleanup_expired_cache(
    api_key_name: str = Depends(require_api_key)
):
    """Clean up expired cache entries"""
    from ..database.connection import get_async_session
    from ..database.repositories import CacheRepository
    
    async with get_async_session() as session:
        cache_repo = CacheRepository(session)
        cleaned_count = await cache_repo.cleanup_expired_cache()
    
    return {"message": f"Cleaned up {cleaned_count} expired cache entries"}


# Provider management
@app.get("/providers")
async def list_providers(
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine)
):
    """List available LLM providers and their capabilities"""
    
    providers_info = {}
    
    for name, provider in extraction_engine.provider_manager.providers.items():
        providers_info[name] = {
            "name": name,
            "available_models": provider.get_available_models(),
            "default_model": provider.default_model,
            "healthy": extraction_engine.provider_manager.provider_health.get(name, False)
        }
    
    return {
        "providers": providers_info,
        "total_providers": len(providers_info),
        "healthy_providers": sum(1 for info in providers_info.values() if info["healthy"])
    }


@app.post("/providers/{provider_name}/test")
async def test_provider(
    provider_name: str,
    test_request: Optional[Dict[str, Any]] = None,
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine),
    api_key_name: Optional[str] = Depends(optional_api_key)
):
    """Test a specific LLM provider"""
    
    if provider_name not in extraction_engine.provider_manager.providers:
        raise HTTPException(status_code=404, detail=f"Provider '{provider_name}' not found")
    
    from ..llm_providers.base import LLMRequest
    
    test_prompt = test_request.get('prompt', 'Hello, this is a test message.') if test_request else 'Hello, this is a test message.'
    
    llm_request = LLMRequest(
        prompt=test_prompt,
        max_tokens=50,
        temperature=0.1
    )
    
    provider = extraction_engine.provider_manager.providers[provider_name]
    response = await provider.generate(llm_request)
    
    return {
        "provider": provider_name,
        "test_successful": response.success,
        "response_time": response.processing_time,
        "tokens_used": response.tokens_used,
        "cost_estimate": response.cost_estimate,
        "error_message": response.error_message if not response.success else None
    }


if __name__ == "__main__":
    import uvicorn
    uvicorn.run(
        "main:app",
        host=settings.api_host,
        port=settings.api_port,
        workers=settings.api_workers if not settings.debug else 1,
        reload=settings.debug
    )