import os
import pytest

from utils.mongo._sync.client_manager import MongoClientManager
from utils.mongo._sync.crud import (
    insert_document,
    find_document,
    delete_document,
)
from utils.mongo._sync.indexing import ensure_indexes
from utils.mongo._sync.health import ping


@pytest.mark.skipif(not os.getenv("MONGO_URI"), reason="MONGO_URI not set")
def test_mongo_crud_and_index_health():
    uri = os.getenv("MONGO_URI")
    db_name = os.getenv("MONGO_DB_NAME", "test_db")

    mgr = MongoClientManager(uri, db_name)
    client, db = mgr.get_client_and_db()
    col = db["test_items"]
    col.drop()

    # CRUD
    doc_id = insert_document(db, "test_items", {"name": "alpha", "value": 1})
    doc = find_document(db, "test_items", {"_id": doc_id})
    assert doc and doc["name"] == "alpha"

    # Indexing
    ensure_indexes(col, [("name", 1)])
    idx_names = [i["name"] for i in col.list_indexes()]
    assert any("name_1" == n for n in idx_names)

    # Health
    assert ping(db)["ok"] is True

    # Cleanup
    assert delete_document(db, "test_items", {"_id": doc_id}) == 1
    col.drop()
    mgr.close_client()
