import asyncio
import json
from typing import Dict, List, Optional, Any
from datetime import datetime, timedelta
import structlog
from redis import asyncio as aioredis
from tenacity import retry, stop_after_attempt, wait_exponential

from app.config import settings
from ..models.extraction import BatchExtractionJob, ExtractionStatus, ExtractionResult
from ..core.extraction_engine import ExtractionEngine
import hmac
import hashlib
from enum import Enum

logger = structlog.get_logger()


def _dump(data: Dict[str, Any]) -> str:
    return json.dumps(
        data, default=lambda v: v.value if isinstance(v, Enum) else str(v)
    )


def _load(raw: bytes) -> Dict[str, Any]:
    """Parse a stored job. Old jobs hold enums as "ExtractionStatus.PENDING"."""
    job = json.loads(raw)
    enums = [(job, "status"), (job.get("request", {}), "mode")]
    enums += [(result, "status") for result in job.get("results", [])]
    for item, key in enums:
        if key in item:
            item[key] = item[key].rpartition(".")[2].lower()
    return job


class JobManager:
    def __init__(self):
        self.redis: Optional[aioredis.Redis] = None
        self.extraction_engine: Optional[ExtractionEngine] = None
        self._workers: List[asyncio.Task] = []
        self._shutdown = False

        self.pending_queue = "scraping:jobs:pending"
        self.processing_queue = "scraping:jobs:processing"
        self.completed_queue = "scraping:jobs:completed"
        self.failed_queue = "scraping:jobs:failed"

        # Hash of job summaries. Jobs saved by older versions also hold their request
        # and results here; newer ones keep those under the two keys below.
        self.jobs_storage = "scraping:jobs:data"

    def _request_key(self, job_id: str) -> str:
        return f"scraping:jobs:request:{job_id}"

    def _results_key(self, job_id: str) -> str:
        return f"scraping:jobs:results:{job_id}"

    async def initialize(self):
        """Initialize Redis connection and start workers"""
        try:
            self.redis = await aioredis.from_url(settings.redis_url)
            self.extraction_engine = ExtractionEngine()

            num_workers = getattr(settings, "job_workers", 3)
            for i in range(num_workers):
                worker_task = asyncio.create_task(self._worker(f"worker-{i}"))
                self._workers.append(worker_task)

            logger.info("Job manager initialized", workers=num_workers)

        except Exception as e:
            logger.error("Failed to initialize job manager", error=str(e))
            raise

    async def submit_job(self, job: BatchExtractionJob) -> str:
        """Submit a batch extraction job to the queue"""
        try:
            job.status = ExtractionStatus.PENDING
            job.created_at = datetime.utcnow()

            await self._write_job(job)

            await self.redis.lpush(self.pending_queue, job.id)

            logger.info("Job submitted", job_id=job.id, total_urls=job.total_urls)
            return job.id

        except Exception as e:
            logger.error("Failed to submit job", job_id=job.id, error=str(e))
            raise

    async def get_job(self, job_id: str) -> Optional[BatchExtractionJob]:
        """Get job by ID"""
        try:
            pipe = self.redis.pipeline(transaction=True)
            pipe.hget(self.jobs_storage, job_id)
            pipe.get(self._request_key(job_id))
            pipe.lrange(self._results_key(job_id), 0, -1)
            job_data, request, results = await pipe.execute()
            if not job_data:
                return None

            job_dict = _load(job_data)
            stored = job_dict.get("stored_results")
            if stored is not None:
                if not request or len(results) < stored:
                    logger.error("Job data evicted from Redis", job_id=job_id)
                    return None
                job_dict["request"] = json.loads(request)
                job_dict["results"] = [json.loads(r) for r in results[:stored]]

            job = BatchExtractionJob(**job_dict)
            job._stored_results = stored
            return job

        except Exception as e:
            logger.error("Failed to get job", job_id=job_id, error=str(e))
            return None

    async def update_job(self, job: BatchExtractionJob):
        """Update job in storage"""
        try:
            await self._write_job(job)
        except Exception as e:
            logger.error("Failed to update job", job_id=job.id, error=str(e))

    async def _write_job(self, job: BatchExtractionJob):
        """Save the summary and any results not stored yet, all or nothing.

        redis-py resends a transaction whose reply was lost, so the append first trims
        the list to the results known to be stored.
        """
        stored, total = job._stored_results, len(job.results)
        new_results = job.results[stored or 0 :]
        summary = job.dict(exclude={"request", "results"})
        summary["stored_results"] = total
        results_key = self._results_key(job.id)

        pipe = self.redis.pipeline(transaction=True)
        if stored is None:
            pipe.set(self._request_key(job.id), _dump(job.request.dict()))
        else:
            pipe.touch(self._request_key(job.id))
        if new_results or stored is None:
            if stored:
                pipe.ltrim(results_key, 0, stored - 1)
            else:
                pipe.delete(results_key)
        if new_results:
            pipe.rpush(results_key, *[_dump(r.dict()) for r in new_results])
        pipe.hset(self.jobs_storage, job.id, _dump(summary))
        replies = await pipe.execute()

        if not replies[0] or (new_results and replies[-2] != total):
            logger.warning("Job data evicted from Redis, saving again", job_id=job.id)
            job._stored_results = None
            await self._write_job(job)
        else:
            job._stored_results = total

    async def cancel_job(self, job_id: str) -> bool:
        """Cancel a pending or processing job"""
        try:
            job = await self.get_job(job_id)
            if not job:
                return False

            if job.status in [
                ExtractionStatus.COMPLETED,
                ExtractionStatus.FAILED,
                ExtractionStatus.CANCELLED,
            ]:
                return False

            await self.redis.lrem(self.pending_queue, 0, job_id)

            job.status = ExtractionStatus.CANCELLED
            job.completed_at = datetime.utcnow()
            await self.update_job(job)

            await self.redis.lpush(self.completed_queue, job_id)

            logger.info("Job cancelled", job_id=job_id)
            return True

        except Exception as e:
            logger.error("Failed to cancel job", job_id=job_id, error=str(e))
            return False

    async def list_jobs(
        self, limit: int = 50, offset: int = 0, status: Optional[str] = None
    ) -> List[Dict[str, Any]]:
        """List jobs with optional filtering"""
        try:
            job_keys = await self.redis.hkeys(self.jobs_storage)
            page_keys = job_keys[offset : offset + limit]
            if not page_keys:
                return []

            raw_jobs = await self.redis.hmget(self.jobs_storage, page_keys)
            jobs = []
            for job_data in raw_jobs:
                if not job_data:
                    continue
                job_dict = _load(job_data)

                if status and job_dict.get("status") != status:
                    continue

                jobs.append(
                    {
                        "id": job_dict["id"],
                        "name": job_dict.get("name"),
                        "status": job_dict["status"],
                        "progress": job_dict["progress"],
                        "total_urls": job_dict["total_urls"],
                        "completed_urls": job_dict["completed_urls"],
                        "failed_urls": job_dict["failed_urls"],
                        "total_cost": job_dict["total_cost"],
                        "created_at": job_dict["created_at"],
                        "completed_at": job_dict.get("completed_at"),
                    }
                )

            return jobs

        except Exception as e:
            logger.error("Failed to list jobs", error=str(e))
            return []

    @retry(
        stop=stop_after_attempt(3), wait=wait_exponential(multiplier=1, min=4, max=10)
    )
    async def _worker(self, worker_name: str):
        """Background worker to process jobs"""
        logger.info("Worker started", worker=worker_name)

        while not self._shutdown:
            try:
                job_data = await self.redis.brpop(self.pending_queue, timeout=5)

                if not job_data:
                    continue

                job_id = job_data[1].decode("utf-8")
                logger.info("Processing job", worker=worker_name, job_id=job_id)

                job = await self.get_job(job_id)
                if not job:
                    logger.error("Job not found", job_id=job_id)
                    continue

                job.status = ExtractionStatus.PROCESSING
                job.started_at = datetime.utcnow()
                await self.update_job(job)

                await self.redis.lpush(self.processing_queue, job_id)

                try:
                    await self._process_job(job, worker_name)

                    pipe = self.redis.pipeline(transaction=False)
                    pipe.lrem(self.processing_queue, 0, job_id)
                    pipe.lpush(self.completed_queue, job_id)
                    await pipe.execute()

                except Exception as e:
                    logger.error(
                        "Job processing failed",
                        worker=worker_name,
                        job_id=job_id,
                        error=str(e),
                    )

                    job.status = ExtractionStatus.FAILED
                    job.completed_at = datetime.utcnow()
                    await self.update_job(job)

                    pipe = self.redis.pipeline(transaction=False)
                    pipe.lrem(self.processing_queue, 0, job_id)
                    pipe.lpush(self.failed_queue, job_id)
                    await pipe.execute()

            except asyncio.CancelledError:
                logger.info("Worker cancelled", worker=worker_name)
                break
            except Exception as e:
                logger.error("Worker error", worker=worker_name, error=str(e))
                await asyncio.sleep(5)

        logger.info("Worker stopped", worker=worker_name)

    async def _process_job(self, job: BatchExtractionJob, worker_name: str):
        """Process a single batch job"""
        logger.info("Starting job processing", job_id=job.id, worker=worker_name)

        batch_size = 5
        urls = job.request.urls

        for i in range(0, len(urls), batch_size):
            if self._shutdown:
                break

            batch_urls = urls[i : i + batch_size]

            batch_request = job.request.copy()
            batch_request.urls = batch_urls

            batch_results = await self.extraction_engine.extract_batch(batch_request)

            for result in batch_results:
                job.results.append(result)

                if result.status == ExtractionStatus.COMPLETED:
                    job.completed_urls += 1
                else:
                    job.failed_urls += 1

            job.update_progress()
            await self.update_job(job)

            if job.request.webhook_url:
                await self._send_webhook_notification(job, "progress")

            logger.info(
                "Batch processed",
                job_id=job.id,
                worker=worker_name,
                progress=job.progress,
                completed=job.completed_urls,
                failed=job.failed_urls,
            )

        job.completed_at = datetime.utcnow()
        await self.update_job(job)

        if job.request.webhook_url:
            await self._send_webhook_notification(job, "completed")

        logger.info("Job processing completed", job_id=job.id, worker=worker_name)

    async def _send_webhook_notification(
        self, job: BatchExtractionJob, event_type: str
    ):
        """Send webhook notification for job events"""
        try:
            import httpx

            payload = {
                "event": event_type,
                "job_id": job.id,
                "status": job.status.value,
                "progress": job.progress,
                "completed_urls": job.completed_urls,
                "failed_urls": job.failed_urls,
                "total_cost": job.total_cost,
                "timestamp": datetime.utcnow().isoformat(),
            }

            headers = {}
            if settings.webhook_secret:
                body = json.dumps(payload, separators=(",", ":"))
                signature = hmac.new(
                    key=settings.webhook_secret.encode("utf-8"),
                    msg=body.encode("utf-8"),
                    digestmod=hashlib.sha256,
                ).hexdigest()
                headers["X-Webhook-Signature"] = signature

            async with httpx.AsyncClient() as client:
                response = await client.post(
                    job.request.webhook_url,
                    json=payload,
                    headers=headers,
                    timeout=10,
                )

                if response.status_code == 200:
                    logger.info("Webhook sent", job_id=job.id, event=event_type)
                else:
                    logger.warning(
                        "Webhook failed", job_id=job.id, status=response.status_code
                    )

        except Exception as e:
            logger.error("Webhook error", job_id=job.id, error=str(e))
            try:
                max_retries = getattr(settings, "webhook_max_retries", 3)
                backoff = getattr(settings, "webhook_backoff_seconds", 2)
                import asyncio

                for attempt in range(1, max_retries + 1):
                    await asyncio.sleep(backoff * attempt)
                    try:
                        await self._send_webhook_notification(job, event_type)
                        break
                    except Exception:
                        continue
            except Exception:
                pass

    async def get_queue_stats(self) -> Dict[str, int]:
        """Get queue statistics"""
        try:
            pipe = self.redis.pipeline(transaction=False)
            pipe.llen(self.pending_queue)
            pipe.llen(self.processing_queue)
            pipe.llen(self.completed_queue)
            pipe.llen(self.failed_queue)
            pipe.hlen(self.jobs_storage)
            pending, processing, completed, failed, total_jobs = await pipe.execute()
            return {
                "pending": pending,
                "processing": processing,
                "completed": completed,
                "failed": failed,
                "total_jobs": total_jobs,
            }
        except Exception as e:
            logger.error("Failed to get queue stats", error=str(e))
            return {}

    async def cleanup_old_jobs(self, days: int = 7):
        """Clean up jobs older than specified days"""
        try:
            cutoff_date = datetime.utcnow() - timedelta(days=days)

            job_keys = await self.redis.hkeys(self.jobs_storage)
            cleaned_count = 0

            for job_key in job_keys:
                job_data = await self.redis.hget(self.jobs_storage, job_key)
                if job_data:
                    job_dict = json.loads(job_data)
                    created_at = datetime.fromisoformat(
                        job_dict["created_at"].replace("Z", "+00:00")
                    )

                    if created_at < cutoff_date:
                        job_id = job_dict["id"]
                        pipe = self.redis.pipeline(transaction=True)
                        pipe.hdel(self.jobs_storage, job_key)
                        pipe.delete(self._request_key(job_id))
                        pipe.delete(self._results_key(job_id))
                        await pipe.execute()
                        cleaned_count += 1

            logger.info("Old jobs cleaned up", count=cleaned_count, days=days)

        except Exception as e:
            logger.error("Failed to cleanup old jobs", error=str(e))

    async def cleanup(self):
        """Cleanup resources"""
        self._shutdown = True

        for worker in self._workers:
            worker.cancel()

        if self._workers:
            await asyncio.gather(*self._workers, return_exceptions=True)

        if self.redis:
            await self.redis.close()

        if self.extraction_engine:
            await self.extraction_engine.cleanup()

        logger.info("Job manager cleaned up")
