from fastapi import APIRouter, HTTPException
from typing import Optional
from fastapi.responses import JSONResponse
import os

from utils.mongo._async.mongo_client_manager import MongoClientManager
from utils.logger import setup_logger

logger = setup_logger(__name__)

router = APIRouter()


async def get_mongo_db():
    try:
        mongo_client_manager = MongoClientManager(
            os.getenv("MONGO_DB_URI"), os.getenv("MONGO_DB_NAME")
        )
        _, db = await mongo_client_manager.get_client_and_db()
        return db
    except Exception as e:
        logger.error(f"Failed to initialize MongoDB connection: {str(e)}")
        raise HTTPException(status_code=503, detail="MongoDB connection failed")


async def mongodb_ping(db):
    try:
        result = await db.command("ping")
        return result
    except Exception as e:
        logger.error(f"MongoDB ping command failed: {str(e)}")
        raise HTTPException(status_code=503, detail="MongoDB ping command failed")


@router.get("/health")
async def health_check(
    mongo_db_check: Optional[int] = 1,
):
    try:
        service_status = {"status": "ok", "code": 200}
        mongo_status = {"status": "not checked", "code": None}

        if mongo_db_check:
            try:
                mongo_db = await get_mongo_db()
                await mongodb_ping(mongo_db)
                mongo_status = {"status": "ok", "code": 200}
            except HTTPException as e:
                logger.warning(f"MongoDB check failed: {e.detail}")
                mongo_status = {"status": "failed", "code": 503}
                service_status = {"status": "failed", "code": 503}

        response = {
            "serviceStatus": service_status,
            "mongoStatus": mongo_status,
        }

        return JSONResponse(content=response, status_code=service_status["code"])

    except Exception as e:
        logger.error(f"Unexpected error in health check: {str(e)}")
        raise HTTPException(status_code=500, detail="Internal server error")
