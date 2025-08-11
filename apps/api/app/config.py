from pydantic import Field
from pydantic_settings import BaseSettings
from typing import Optional, List


class Settings(BaseSettings):
    # Application
    app_name: str = Field(default="Intelligent Web Scraping Platform")
    app_version: str = Field(default="0.1.0")
    debug: bool = Field(default=False)
    log_level: str = Field(default="INFO")

    # API base path
    api_v1_str: str = Field(default="/api/v1")

    # API Configuration
    api_host: str = Field(default="0.0.0.0")
    api_port: int = Field(default=8000)
    api_workers: int = Field(default=4)

    # Database
    database_url: str = Field(
        default="postgresql://user:password@localhost:5432/scraping_db"
    )

    # Redis
    redis_url: str = Field(default="redis://localhost:6379")
    job_workers: int = Field(default=3)
    respect_robots: bool = Field(default=True)
    robots_cache_ttl_seconds: int = Field(default=3600)

    # LLM Providers
    openai_api_key: Optional[str] = Field(default=None)
    anthropic_api_key: Optional[str] = Field(default=None)
    google_api_key: Optional[str] = Field(default=None)
    azure_openai_api_key: Optional[str] = Field(default=None)
    azure_openai_endpoint: Optional[str] = Field(default=None)
    together_api_key: Optional[str] = Field(default=None)
    nvidia_api_key: Optional[str] = Field(default=None)

    # Browser Configuration
    headless_browser: bool = Field(default=True)
    browser_timeout: int = Field(default=30)
    max_concurrent_browsers: int = Field(default=5)

    # Cost Optimization
    enable_token_compression: bool = Field(default=True)
    enable_caching: bool = Field(default=True)
    cache_ttl: int = Field(default=3600)

    # Webhooks
    webhook_secret: Optional[str] = Field(default=None)
    webhook_max_retries: int = Field(default=3)
    webhook_backoff_seconds: int = Field(default=2)

    # Proxies
    proxies_enabled: bool = Field(default=False)
    proxy_list: Optional[str] = Field(
        default=None, description="Comma-separated proxy URLs"
    )
    proxy_rotation_strategy: str = Field(default="round_robin")

    # Provider bulk/batch feature flags
    use_openai_batch_api: bool = Field(default=False)
    openai_batch_min_reqs: int = Field(default=20)
    openai_batch_poll_interval: int = Field(default=3)
    openai_batch_timeout_seconds: int = Field(default=300)
    use_anthropic_batch_api: bool = Field(default=False)
    use_gemini_batch_api: bool = Field(default=False)
    gemini_batch_endpoint: Optional[str] = Field(default=None)
    gemini_batch_poll_interval: int = Field(default=3)
    gemini_batch_timeout_seconds: int = Field(default=300)

    # Monitoring
    enable_prometheus: bool = Field(default=True)
    prometheus_port: int = Field(default=9090)

    # Supported LLM Providers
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

    # Default provider selection strategy
    default_provider_strategy: str = Field(
        default="cost_optimized"
    )  # cost_optimized, performance, balanced

    class Config:
        env_file = ".env"
        case_sensitive = False


# Global settings instance
settings = Settings()
