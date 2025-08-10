from typing import List, Dict, Any, Optional

from fastapi import APIRouter, HTTPException, BackgroundTasks, Depends, Request

from app.config import settings
from utils.models.extraction import (
    ExtractionRequest,
    ExtractionResult,
    BatchExtractionJob,
    ExtractionStats,
)
from utils.models.schema import ExtractionSchema, CommonSchemas
from utils.core.extraction_engine import ExtractionEngine
from utils.queue.job_manager import JobManager
from utils.monitoring.metrics import MetricsCollector
from utils.auth.api_key import optional_api_key, require_api_key
from utils.auth.rate_limiting import apply_rate_limit

from utils.platform_error_handling import (
    ScrapingPlatformError,
    ValidationError,
    validate_extraction_request,
)
from utils.batch_optimizer import BatchOptimizer
from utils.logging_config import request_logger, extraction_logger

from app.api.dependencies import (
    get_extraction_engine,
    get_job_manager,
    get_metrics_collector,
)


router = APIRouter(prefix="/platform", tags=["platform"])


@router.get("/")
async def platform_root():
    return {
        "name": settings.app_name,
        "version": settings.app_version,
        "status": "running",
        "docs_url": "/docs",
    }


@router.get("/health")
async def health_check(
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine),
):
    try:
        provider_health = await extraction_engine.provider_manager.health_check()
        return {"status": "healthy", "providers": provider_health, "timestamp": "now"}
    except Exception:
        raise HTTPException(status_code=503, detail="Service unhealthy")


@router.post("/extract", response_model=ExtractionResult)
async def extract_single(
    extraction_request: Dict[str, Any],
    request: Request,
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine),
    metrics: MetricsCollector = Depends(get_metrics_collector),
    api_key_name: Optional[str] = Depends(optional_api_key),
):
    await apply_rate_limit(request, api_key_name, "extraction")

    validated_request = validate_extraction_request(extraction_request)
    request_obj = ExtractionRequest(**validated_request)

    if len(request_obj.urls) != 1:
        raise ValidationError("Single extraction requires exactly one URL")

    extraction_logger.log_extraction_start(
        job_id=request_obj.id,
        urls_count=1,
        schema_name=request_obj.schema.get("name", "custom"),
        provider=request_obj.preferred_provider,
    )

    result = await extraction_engine.extract_single(request_obj)

    metrics.record_extraction(result)

    extraction_logger.log_extraction_complete(
        job_id=request_obj.id,
        duration=result.processing_time,
        successful_count=1 if result.status.value == "completed" else 0,
        failed_count=1 if result.status.value == "failed" else 0,
        total_cost=result.cost_estimate,
        total_tokens=result.tokens_used,
    )

    return result


@router.post("/extract/batch", response_model=Dict[str, str])
async def extract_batch(
    request: ExtractionRequest,
    background_tasks: BackgroundTasks,
    job_manager: JobManager = Depends(get_job_manager),
):
    try:
        if not request.urls:
            raise HTTPException(status_code=400, detail="No URLs provided")

        job = BatchExtractionJob(request=request, total_urls=len(request.urls))
        job_id = await job_manager.submit_job(job)

        return {
            "job_id": job_id,
            "status": "submitted",
            "total_urls": len(request.urls),
            "message": "Batch extraction job submitted successfully",
        }
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@router.get("/jobs/{job_id}", response_model=BatchExtractionJob)
async def get_job_status(
    job_id: str, job_manager: JobManager = Depends(get_job_manager)
):
    try:
        job = await job_manager.get_job(job_id)
        if not job:
            raise HTTPException(status_code=404, detail="Job not found")
        return job
    except HTTPException:
        raise
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@router.get("/jobs/{job_id}/results", response_model=List[ExtractionResult])
async def get_job_results(
    job_id: str, job_manager: JobManager = Depends(get_job_manager)
):
    try:
        job = await job_manager.get_job(job_id)
        if not job:
            raise HTTPException(status_code=404, detail="Job not found")
        return job.results
    except HTTPException:
        raise
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@router.delete("/jobs/{job_id}")
async def cancel_job(job_id: str, job_manager: JobManager = Depends(get_job_manager)):
    try:
        success = await job_manager.cancel_job(job_id)
        if not success:
            raise HTTPException(
                status_code=404, detail="Job not found or cannot be cancelled"
            )
        return {"message": "Job cancelled successfully"}
    except HTTPException:
        raise
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@router.post("/schemas/validate")
async def validate_schema(schema: ExtractionSchema):
    try:
        json_schema = schema.to_json_schema()
        return {
            "valid": True,
            "schema": schema,
            "json_schema": json_schema,
            "llm_prompt": schema.to_llm_prompt(),
        }
    except Exception as e:
        raise HTTPException(status_code=400, detail=f"Invalid schema: {str(e)}")


@router.get("/schemas/templates", response_model=Dict[str, ExtractionSchema])
async def get_schema_templates():
    return {
        "ecommerce_product": CommonSchemas.ecommerce_product(),
        "news_article": CommonSchemas.news_article(),
        "job_listing": CommonSchemas.job_listing(),
    }


@router.get("/stats", response_model=ExtractionStats)
async def get_statistics(metrics: MetricsCollector = Depends(get_metrics_collector)):
    return metrics.get_stats()


@router.get("/stats/providers")
async def get_provider_stats(
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine),
):
    return extraction_engine.provider_manager.get_provider_stats()


@router.get("/jobs", response_model=List[Dict[str, Any]])
async def list_jobs(
    limit: int = 50,
    offset: int = 0,
    status: Optional[str] = None,
    job_manager: JobManager = Depends(get_job_manager),
):
    try:
        jobs = await job_manager.list_jobs(limit=limit, offset=offset, status=status)
        return jobs
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@router.post("/extract/bulk")
async def extract_bulk_urls(
    urls: List[str],
    schema: ExtractionSchema,
    background_tasks: BackgroundTasks,
    job_manager: JobManager = Depends(get_job_manager),
):
    try:
        if not urls:
            raise HTTPException(status_code=400, detail="No URLs provided")

        request = ExtractionRequest(urls=urls, schema=schema.dict(), mode="batch")
        job = BatchExtractionJob(request=request, total_urls=len(urls))
        job_id = await job_manager.submit_job(job)
        return {"job_id": job_id, "status": "submitted", "total_urls": len(urls)}
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@router.post("/extract/optimize")
async def optimize_batch(
    optimization_request: Dict[str, Any],
    request: Request,
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine),
    api_key_name: Optional[str] = Depends(optional_api_key),
):
    await apply_rate_limit(request, api_key_name, "optimization")
    validated_request = validate_extraction_request(optimization_request)
    optimizer = BatchOptimizer(extraction_engine.provider_manager)
    plan = optimizer.create_processing_plan(
        urls=validated_request["urls"],
        schema=validated_request["schema"],
        strategy=optimization_request.get("strategy", "balanced"),
    )
    return plan


@router.post("/admin/api-keys")
async def create_api_key(
    key_request: Dict[str, str],
    api_key_name: str = Depends(require_api_key),
):
    from utils.auth.api_key import generate_api_key
    from utils.database.connection import get_async_session
    from utils.database.repositories import ApiKeyRepository

    api_key, key_hash = generate_api_key()

    async with get_async_session() as session:
        api_key_repo = ApiKeyRepository(session)
        await api_key_repo.create_api_key(
            key_hash=key_hash,
            name=key_request.get("name", "Generated Key"),
            description=key_request.get("description", ""),
        )

    return {
        "api_key": api_key,
        "name": key_request.get("name", "Generated Key"),
        "message": "API key created successfully. Store it securely - it won't be shown again.",
    }


@router.get("/admin/errors")
async def get_error_statistics(api_key_name: str = Depends(require_api_key)):
    from utils.platform_error_handling import error_tracker

    return error_tracker.get_error_stats()


@router.get("/rate-limit")
async def get_rate_limit_info(
    request: Request, api_key_name: Optional[str] = Depends(optional_api_key)
):
    from utils.auth.rate_limiting import rate_limiter

    return rate_limiter.get_rate_limit_info(request, api_key_name)


@router.get("/admin/cache/stats")
async def get_cache_statistics(api_key_name: str = Depends(require_api_key)):
    from utils.database.connection import get_async_session
    from utils.database.repositories import CacheRepository

    async with get_async_session() as session:
        cache_repo = CacheRepository(session)
        stats = await cache_repo.get_cache_stats()

    return stats


@router.delete("/admin/cache/cleanup")
async def cleanup_expired_cache(api_key_name: str = Depends(require_api_key)):
    from utils.database.connection import get_async_session
    from utils.database.repositories import CacheRepository

    async with get_async_session() as session:
        cache_repo = CacheRepository(session)
        cleaned_count = await cache_repo.cleanup_expired_cache()

    return {"message": f"Cleaned up {cleaned_count} expired cache entries"}


@router.get("/providers")
async def list_providers(
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine),
):
    providers_info = {}
    for name, provider in extraction_engine.provider_manager.providers.items():
        providers_info[name] = {
            "name": name,
            "available_models": provider.get_available_models(),
            "default_model": provider.default_model,
            "healthy": extraction_engine.provider_manager.provider_health.get(
                name, False
            ),
        }

    return {
        "providers": providers_info,
        "total_providers": len(providers_info),
        "healthy_providers": sum(
            1 for info in providers_info.values() if info["healthy"]
        ),
    }


@router.post("/providers/{provider_name}/test")
async def test_provider(
    provider_name: str,
    test_request: Optional[Dict[str, Any]] = None,
    extraction_engine: ExtractionEngine = Depends(get_extraction_engine),
    api_key_name: Optional[str] = Depends(optional_api_key),
):
    if provider_name not in extraction_engine.provider_manager.providers:
        raise HTTPException(
            status_code=404, detail=f"Provider '{provider_name}' not found"
        )

    from utils.llm_providers.base import LLMRequest

    test_prompt = (
        test_request.get("prompt", "Hello, this is a test message.")
        if test_request
        else "Hello, this is a test message."
    )

    llm_request = LLMRequest(prompt=test_prompt, max_tokens=50, temperature=0.1)
    provider = extraction_engine.provider_manager.providers[provider_name]
    response = await provider.generate(llm_request)

    return {
        "provider": provider_name,
        "test_successful": response.success,
        "response_time": response.processing_time,
        "tokens_used": response.tokens_used,
        "cost_estimate": response.cost_estimate,
        "error_message": response.error_message if not response.success else None,
    }
