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

    # LLM Providers
    openai_api_key: Optional[str] = Field(default=None)
    anthropic_api_key: Optional[str] = Field(default=None)
    google_api_key: Optional[str] = Field(default=None)

    # Browser Configuration
    headless_browser: bool = Field(default=True)
    browser_timeout: int = Field(default=30)
    max_concurrent_browsers: int = Field(default=5)

    # Cost Optimization
    enable_token_compression: bool = Field(default=True)
    enable_caching: bool = Field(default=True)
    cache_ttl: int = Field(default=3600)

    # Monitoring
    enable_prometheus: bool = Field(default=True)
    prometheus_port: int = Field(default=9090)

    # Supported LLM Providers
    supported_providers: List[str] = Field(
        default=["openai", "anthropic", "google", "together", "nvidia"]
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
