from __future__ import annotations

import threading
from pymongo import MongoClient
from typing import Tuple

from utils.logger import setup_logger

logger = setup_logger(__name__)


class MongoClientManager:

    def __init__(self, uri: str, db_name: str):
        self.uri = uri
        self.db_name = db_name
        self._local_storage = threading.local()

    def _initialize_client(self) -> MongoClient:
        logger.debug("Initializing sync MongoDB client for DB: %s", self.db_name)
        client = MongoClient(self.uri)
        logger.info("Sync MongoDB client initialized for DB: %s", self.db_name)
        return client

    def get_client_and_db(self):
        client = getattr(self._local_storage, "client", None)
        if client is None:
            client = self._local_storage.client = self._initialize_client()
        return client, client[self.db_name]

    def close_client(self):
        client = getattr(self._local_storage, "client", None)
        if client is not None:
            self._local_storage.client = None
            client.close()
