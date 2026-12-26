"""Jobs that are cancelled or interrupted by a shutdown while they run."""

import asyncio

import pytest

from test_job_storage import Engine, _job, _manager
from utils.models.extraction import ExtractionStatus
from utils.queue.job_manager import JobManager

pytestmark = pytest.mark.asyncio


class SlowEngine(Engine):
    """Opens pages until `limit`; the rest hang until the caller is cancelled."""

    def __init__(self, limit, then=None):
        self.limit = limit
        self.then = then
        self.opened = []

    async def extract_batch(self, request):
        self.opened += request.urls
        if len(self.opened) > self.limit:
            if self.then:
                await self.then()
            else:
                await asyncio.Event().wait()
        return await super().extract_batch(request)

    async def cleanup(self):
        pass


def _record_webhooks(manager):
    events = []

    async def record(job, event):
        events.append((event, job.status.value, len(job.results)))

    manager._send_webhook_notification = record
    return events


async def _wait_for_results(manager, job, count):
    async with asyncio.timeout(5):
        while len((await manager.get_job(job.id)).results) < count:
            await asyncio.sleep(0)


async def _next_process(redis):
    """A new API process on the same Redis"""
    manager = JobManager()
    manager.redis = redis
    redis.manager = manager
    manager.extraction_engine = SlowEngine(1000)
    return manager


async def _shut_down(manager):
    manager.redis.close = _nothing
    await asyncio.wait_for(manager.cleanup(), 5)


async def _nothing():
    pass


def _filed(redis, manager, job):
    queues = ("pending_queue", "processing_queue", "completed_queue", "failed_queue")
    return [
        queue
        for queue in queues
        for job_id in redis.data.get(getattr(manager, queue), [])
        if job_id.decode() == job.id
    ]


@pytest.mark.parametrize("urls", ["different", "repeated"])
async def test_next_process_continues_a_job_that_shutdown_interrupted(urls):
    manager = _manager()
    manager.extraction_engine = SlowEngine(12)
    job = _job(23)
    if urls == "repeated":  # takes the path without a window
        job.request.urls[22] = job.request.urls[0]
    await manager.submit_job(job)
    manager._workers = [asyncio.create_task(manager._worker("w"))]
    await _wait_for_results(manager, job, 10)

    await _shut_down(manager)

    saved = await manager.get_job(job.id)
    assert (saved.status, len(saved.results)) == (ExtractionStatus.PENDING, 10)
    assert _filed(manager.redis, manager, job) == ["pending_queue"]

    resumed = await _next_process(manager.redis)
    job.request.webhook_url = "http://hook"
    events = _record_webhooks(resumed)
    await resumed._worker("w")

    # Stored pages are not opened, and not paid for, again.
    assert resumed.extraction_engine.opened == job.request.urls[10:]
    saved = await resumed.get_job(job.id)
    assert [r.url for r in saved.results] == job.request.urls
    assert (saved.completed_urls, saved.progress) == (23, 100)
    assert saved.status == ExtractionStatus.COMPLETED
    assert _filed(resumed.redis, resumed, job) == ["completed_queue"]
    assert events == []  # the stored request has no webhook


async def test_job_interrupted_after_its_last_url_still_completes():
    manager = _manager()
    job = _job(5)
    job.request.webhook_url = "http://hook"
    await manager.submit_job(job)

    async def hang(job, event):
        await asyncio.Event().wait()

    manager._send_webhook_notification = hang
    manager._workers = [asyncio.create_task(manager._worker("w"))]
    manager.extraction_engine.cleanup = _nothing
    await _wait_for_results(manager, job, 5)
    await _shut_down(manager)
    assert _filed(manager.redis, manager, job) == ["pending_queue"]

    resumed = await _next_process(manager.redis)
    events = _record_webhooks(resumed)
    await resumed._worker("w")

    assert resumed.extraction_engine.opened == []
    assert (await resumed.get_job(job.id)).status == ExtractionStatus.COMPLETED
    assert events == [("completed", "completed", 5)]
    assert _filed(resumed.redis, resumed, job) == ["completed_queue"]


async def test_finished_job_is_not_repeated_by_a_later_shutdown():
    manager = _manager()
    manager.extraction_engine = SlowEngine(1000)
    job = _job(7)
    await manager.submit_job(job)
    await manager._worker("w")
    await _shut_down(manager)
    assert (await manager.get_job(job.id)).status == ExtractionStatus.COMPLETED
    assert _filed(manager.redis, manager, job) == ["completed_queue"]


async def test_cancelling_a_running_job_stops_it():
    manager = _manager()
    job = _job(100)
    job.request.webhook_url = "http://hook"
    events = _record_webhooks(manager)

    async def cancel_once():
        manager.extraction_engine.then = _nothing
        assert await manager.cancel_job(job.id)

    manager.extraction_engine = SlowEngine(12, cancel_once)
    await manager.submit_job(job)
    await asyncio.wait_for(manager._worker("w"), 5)

    saved = await manager.get_job(job.id)
    assert saved.status == ExtractionStatus.CANCELLED
    assert len(manager.extraction_engine.opened) < 50
    # What was already read stays, and the counts match it.
    assert saved.completed_urls == len(saved.results) < 50
    assert [r.url for r in saved.results] == job.request.urls[: len(saved.results)]
    assert "completed" not in [event for event, *_ in events]
    assert _filed(manager.redis, manager, job) == ["completed_queue"]
    assert not await manager.cancel_job(job.id)


@pytest.mark.parametrize("when", ["before the first save", "during shutdown"])
async def test_cancel_wins_over_a_worker_that_has_the_job(when):
    manager = _manager()
    manager.extraction_engine = SlowEngine(7)
    job = _job(20)
    await manager.submit_job(job)

    if when == "before the first save":
        get_job = manager.get_job

        async def cancel_after_reading(job_id):
            manager.get_job = get_job
            read = await get_job(job_id)
            assert await manager.cancel_job(job_id)
            return read

        manager.get_job = cancel_after_reading
        await asyncio.wait_for(manager._worker("w"), 5)
        assert manager.extraction_engine.opened == []
    else:
        manager._workers = [asyncio.create_task(manager._worker("w"))]
        await _wait_for_results(manager, job, 5)
        assert await manager.cancel_job(job.id)
        await _shut_down(manager)

    assert (await manager.get_job(job.id)).status == ExtractionStatus.CANCELLED
    assert _filed(manager.redis, manager, job) == ["completed_queue"]


async def test_failing_engine_files_the_job_as_failed():
    manager = _manager()

    async def broken(request):
        raise RuntimeError("engine down")

    manager.extraction_engine.extract_batch = broken
    job = _job(3)
    await manager.submit_job(job)
    await manager._worker("w")
    assert (await manager.get_job(job.id)).status == ExtractionStatus.FAILED
    assert _filed(manager.redis, manager, job) == ["failed_queue"]
