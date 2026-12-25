from pydantic import Field
from pydantic_settings import BaseSettings
from typing import Optional, List


class Settings(BaseSettings):
    app_name: str = Field(default="Intelligent Web Scraping Platform")
    app_version: str = Field(default="0.1.0")
    debug: bool = Field(default=False)
    log_level: str = Field(default="INFO")

    api_v1_str: str = Field(default="/api/v1")

    api_host: str = Field(default="0.0.0.0")
    api_port: int = Field(default=8000)
    api_workers: int = Field(default=4)

    database_url: str = Field(
        default="postgresql://user:password@localhost:5432/scraping_db"
    )

    redis_url: str = Field(default="redis://localhost:6379")
    job_workers: int = Field(default=3)
    respect_robots: bool = Field(default=True)
    robots_cache_ttl_seconds: int = Field(default=3600)

    openai_api_key: Optional[str] = Field(default=None)
    anthropic_api_key: Optional[str] = Field(default=None)
    google_api_key: Optional[str] = Field(default=None)
    azure_openai_api_key: Optional[str] = Field(default=None)
    azure_openai_endpoint: Optional[str] = Field(default=None)
    together_api_key: Optional[str] = Field(default=None)
    nvidia_api_key: Optional[str] = Field(default=None)
    # Limit for one attempt at one provider, SDK retries included. 120s fits a
    # full 4000-token answer at 34 tokens per second.
    llm_timeout_seconds: float = Field(default=120, gt=0)

    headless_browser: bool = Field(default=True)
    browser_timeout: int = Field(default=30)
    max_concurrent_browsers: int = Field(default=5)

    enable_token_compression: bool = Field(default=True)
    enable_caching: bool = Field(default=True)
    cache_ttl: int = Field(default=3600)

    webhook_secret: Optional[str] = Field(default=None)
    webhook_max_retries: int = Field(default=3)
    webhook_backoff_seconds: int = Field(default=2)

    proxies_enabled: bool = Field(default=False)
    proxy_list: Optional[str] = Field(
        default=None, description="Comma-separated proxy URLs"
    )
    proxy_rotation_strategy: str = Field(default="round_robin")

    use_openai_batch_api: bool = Field(default=False)
    openai_batch_min_reqs: int = Field(default=20)
    openai_batch_poll_interval: int = Field(default=3)
    openai_batch_timeout_seconds: int = Field(default=300)
    use_anthropic_batch_api: bool = Field(default=False)
    use_gemini_batch_api: bool = Field(default=False)
    gemini_batch_endpoint: Optional[str] = Field(default=None)
    gemini_batch_poll_interval: int = Field(default=3)
    gemini_batch_timeout_seconds: int = Field(default=300)

    enable_prometheus: bool = Field(default=True)
    prometheus_port: int = Field(default=9090)

    supported_providers: List[str] = Field(
        default=[
            "openai",
            "anthropic",
            "google",
            "azure_openai",
            "together",
            "nvidia",
        ]
    )

    default_provider_strategy: str = Field(
        default="cost_optimized"
    )

    class Config:
        env_file = ".env"
        case_sensitive = False


settings = Settings()
