from __future__ import annotations

from typing import Dict, Any, List, Optional
import httpx


class ScrapingPlatformClient:
    def __init__(
        self,
        base_url: str = "http://localhost:8000/api/v1",
        api_key: Optional[str] = None,
    ):
        self.base_url = base_url.rstrip("/")
        self.api_key = api_key

    def _headers(self) -> Dict[str, str]:
        headers = {"Content-Type": "application/json"}
        if self.api_key:
            headers["Authorization"] = f"Bearer {self.api_key}"
        return headers

    def extract(self, urls: List[str], schema: Dict[str, Any]) -> Dict[str, Any]:
        # Loading the page and the model call take longer than httpx's default 5 s.
        with httpx.Client(timeout=600) as c:
            r = c.post(
                f"{self.base_url}/platform/extract",
                json={"urls": urls, "schema": schema},
                headers=self._headers(),
            )
            r.raise_for_status()
            return r.json()

    def submit_batch(self, urls: List[str], schema: Dict[str, Any]) -> Dict[str, Any]:
        with httpx.Client() as c:
            r = c.post(
                f"{self.base_url}/platform/extract/batch",
                json={"urls": urls, "schema": schema},
                headers=self._headers(),
            )
            r.raise_for_status()
            return r.json()

    def job_status(self, job_id: str) -> Dict[str, Any]:
        with httpx.Client() as c:
            r = c.get(
                f"{self.base_url}/platform/jobs/{job_id}", headers=self._headers()
            )
            r.raise_for_status()
            return r.json()

    def job_results_csv(self, job_id: str) -> str:
        with httpx.Client() as c:
            r = c.get(
                f"{self.base_url}/platform/jobs/{job_id}/results.csv",
                headers=self._headers(),
            )
            r.raise_for_status()
            return r.text

    def job_results_ndjson(self, job_id: str):
        with httpx.Client() as c:
            with c.stream(
                "GET",
                f"{self.base_url}/platform/jobs/{job_id}/results.ndjson",
                headers=self._headers(),
            ) as r:
                r.raise_for_status()
                for line in r.iter_lines():
                    if line:
                        yield line
