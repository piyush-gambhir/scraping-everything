from __future__ import annotations

import threading
from pymongo import MongoClient
from typing import Tuple

from utils.logger import setup_logger

logger = setup_logger(__name__)


class MongoClientManager:
    _local_storage = threading.local()

    def __init__(self, uri: str, db_name: str):
        self.uri = uri
        self.db_name = db_name
        if not hasattr(self._local_storage, "clients"):
            self._local_storage.clients = {}

    def _initialize_client(self) -> MongoClient:
        logger.debug("Initializing sync MongoDB client for DB: %s", self.db_name)
        client = MongoClient(self.uri)
        logger.info("Sync MongoDB client initialized for DB: %s", self.db_name)
        return client

    def get_client_and_db(self) -> Tuple[MongoClient, any]:
        if self.db_name not in self._local_storage.clients:
            self._local_storage.clients[self.db_name] = self._initialize_client()
        client = self._local_storage.clients[self.db_name]
        return client, client[self.db_name]

    def close_client(self) -> None:
        if (
            self.db_name in self._local_storage.clients
            and self._local_storage.clients[self.db_name]
        ):
            try:
                logger.debug("Closing sync MongoDB client for DB: %s", self.db_name)
                self._local_storage.clients[self.db_name].close()
                del self._local_storage.clients[self.db_name]
                logger.info("Sync MongoDB client closed for DB: %s", self.db_name)
            except Exception as e:
                logger.error(
                    "Error closing sync MongoDB client for DB %s: %s", self.db_name, e
                )
