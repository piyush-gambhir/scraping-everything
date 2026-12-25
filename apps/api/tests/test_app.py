from fastapi.testclient import TestClient

from app.main import app


def test_app_starts_and_serves_health_and_schema():
    with TestClient(app) as client:
        health = client.get("/api/v1/platform/health")
        assert health.status_code == 200
        assert health.json()["status"] == "healthy"

        schema = client.get("/api/v1/openapi.json")
        assert schema.status_code == 200
        assert "/api/v1/platform/extract" in schema.json()["paths"]
