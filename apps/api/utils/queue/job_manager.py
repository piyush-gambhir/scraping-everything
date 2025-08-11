import asyncio
import json
from typing import Dict, List, Optional, Any
from datetime import datetime, timedelta
import structlog
import aioredis
from tenacity import retry, stop_after_attempt, wait_exponential

from ..config import settings
from ..models.extraction import BatchExtractionJob, ExtractionStatus, ExtractionResult
from ..core.extraction_engine import ExtractionEngine
import hmac
import hashlib

logger = structlog.get_logger()


class JobManager:
    def __init__(self):
        self.redis: Optional[aioredis.Redis] = None
        self.extraction_engine: Optional[ExtractionEngine] = None
        self._workers: List[asyncio.Task] = []
        self._shutdown = False

        # Queue names
        self.pending_queue = "scraping:jobs:pending"
        self.processing_queue = "scraping:jobs:processing"
        self.completed_queue = "scraping:jobs:completed"
        self.failed_queue = "scraping:jobs:failed"

        # Job storage
        self.jobs_storage = "scraping:jobs:data"

    async def initialize(self):
        """Initialize Redis connection and start workers"""
        try:
            self.redis = await aioredis.from_url(settings.redis_url)
            self.extraction_engine = ExtractionEngine()

            # Start worker processes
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

            # Store job data
            await self.redis.hset(
                self.jobs_storage, job.id, json.dumps(job.dict(), default=str)
            )

            # Add to pending queue
            await self.redis.lpush(self.pending_queue, job.id)

            logger.info("Job submitted", job_id=job.id, total_urls=job.total_urls)
            return job.id

        except Exception as e:
            logger.error("Failed to submit job", job_id=job.id, error=str(e))
            raise

    async def get_job(self, job_id: str) -> Optional[BatchExtractionJob]:
        """Get job by ID"""
        try:
            job_data = await self.redis.hget(self.jobs_storage, job_id)
            if not job_data:
                return None

            job_dict = json.loads(job_data)
            return BatchExtractionJob(**job_dict)

        except Exception as e:
            logger.error("Failed to get job", job_id=job_id, error=str(e))
            return None

    async def update_job(self, job: BatchExtractionJob):
        """Update job in storage"""
        try:
            await self.redis.hset(
                self.jobs_storage, job.id, json.dumps(job.dict(), default=str)
            )
        except Exception as e:
            logger.error("Failed to update job", job_id=job.id, error=str(e))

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

            # Remove from pending queue if present
            await self.redis.lrem(self.pending_queue, 0, job_id)

            # Update job status
            job.status = ExtractionStatus.CANCELLED
            job.completed_at = datetime.utcnow()
            await self.update_job(job)

            # Add to completed queue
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
            # Get all job IDs
            job_keys = await self.redis.hkeys(self.jobs_storage)

            jobs = []
            for job_key in job_keys[offset : offset + limit]:
                job_data = await self.redis.hget(self.jobs_storage, job_key)
                if job_data:
                    job_dict = json.loads(job_data)

                    # Filter by status if specified
                    if status and job_dict.get("status") != status:
                        continue

                    # Return summary information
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
                # Get job from pending queue (blocking with timeout)
                job_data = await self.redis.brpop(self.pending_queue, timeout=5)

                if not job_data:
                    continue

                job_id = job_data[1].decode("utf-8")
                logger.info("Processing job", worker=worker_name, job_id=job_id)

                # Get full job data
                job = await self.get_job(job_id)
                if not job:
                    logger.error("Job not found", job_id=job_id)
                    continue

                # Update job status
                job.status = ExtractionStatus.PROCESSING
                job.started_at = datetime.utcnow()
                await self.update_job(job)

                # Add to processing queue
                await self.redis.lpush(self.processing_queue, job_id)

                try:
                    # Process the job
                    await self._process_job(job, worker_name)

                    # Move to completed queue
                    await self.redis.lrem(self.processing_queue, 0, job_id)
                    await self.redis.lpush(self.completed_queue, job_id)

                except Exception as e:
                    logger.error(
                        "Job processing failed",
                        worker=worker_name,
                        job_id=job_id,
                        error=str(e),
                    )

                    # Update job as failed
                    job.status = ExtractionStatus.FAILED
                    job.completed_at = datetime.utcnow()
                    await self.update_job(job)

                    # Move to failed queue
                    await self.redis.lrem(self.processing_queue, 0, job_id)
                    await self.redis.lpush(self.failed_queue, job_id)

            except asyncio.CancelledError:
                logger.info("Worker cancelled", worker=worker_name)
                break
            except Exception as e:
                logger.error("Worker error", worker=worker_name, error=str(e))
                await asyncio.sleep(5)  # Brief pause before retrying

        logger.info("Worker stopped", worker=worker_name)

    async def _process_job(self, job: BatchExtractionJob, worker_name: str):
        """Process a single batch job"""
        logger.info("Starting job processing", job_id=job.id, worker=worker_name)

        # Process URLs in batches to avoid overwhelming the system
        batch_size = 5
        urls = job.request.urls

        for i in range(0, len(urls), batch_size):
            if self._shutdown:
                break

            batch_urls = urls[i : i + batch_size]

            # Create batch request
            batch_request = job.request.copy()
            batch_request.urls = batch_urls

            # Process batch
            batch_results = await self.extraction_engine.extract_batch(batch_request)

            # Update job with results
            for result in batch_results:
                job.results.append(result)

                if result.status == ExtractionStatus.COMPLETED:
                    job.completed_urls += 1
                else:
                    job.failed_urls += 1

            # Update progress
            job.update_progress()
            await self.update_job(job)

            # Optional: Send webhook notification for progress updates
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

        # Final job completion
        job.completed_at = datetime.utcnow()
        await self.update_job(job)

        # Send completion webhook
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
            # HMAC signature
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
            # Basic retry with backoff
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
            return {
                "pending": await self.redis.llen(self.pending_queue),
                "processing": await self.redis.llen(self.processing_queue),
                "completed": await self.redis.llen(self.completed_queue),
                "failed": await self.redis.llen(self.failed_queue),
                "total_jobs": await self.redis.hlen(self.jobs_storage),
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
                        await self.redis.hdel(self.jobs_storage, job_key)
                        cleaned_count += 1

            logger.info("Old jobs cleaned up", count=cleaned_count, days=days)

        except Exception as e:
            logger.error("Failed to cleanup old jobs", error=str(e))

    async def cleanup(self):
        """Cleanup resources"""
        self._shutdown = True

        # Cancel all workers
        for worker in self._workers:
            worker.cancel()

        # Wait for workers to finish
        if self._workers:
            await asyncio.gather(*self._workers, return_exceptions=True)

        # Close Redis connection
        if self.redis:
            await self.redis.close()

        # Cleanup extraction engine
        if self.extraction_engine:
            await self.extraction_engine.cleanup()

        logger.info("Job manager cleaned up")
