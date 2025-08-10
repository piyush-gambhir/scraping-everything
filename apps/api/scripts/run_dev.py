#!/usr/bin/env python3
"""
Development server runner for the Intelligent Web Scraping Platform
"""

import os
import sys
import asyncio
import subprocess
from pathlib import Path

# Add project root and src to Python path
project_root = Path(__file__).parent.parent
sys.path.insert(0, str(project_root))
sys.path.insert(0, str(project_root / "src"))

from scraping_platform.config import settings


async def check_redis():
    """Check if Redis is running"""
    try:
        import aioredis

        redis = await aioredis.from_url(settings.redis_url)
        await redis.ping()
        await redis.close()
        print("✓ Redis is running")
        return True
    except Exception as e:
        print(f"✗ Redis connection failed: {e}")
        print("Please ensure Redis is running on the configured URL")
        return False


def check_environment():
    """Check if environment is properly configured"""
    print("🔍 Checking environment configuration...")

    # Check for required environment variables
    required_vars = []
    optional_vars = ["OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GOOGLE_API_KEY"]

    missing_required = []
    missing_optional = []

    for var in required_vars:
        if not os.getenv(var):
            missing_required.append(var)

    for var in optional_vars:
        if not os.getenv(var):
            missing_optional.append(var)
        else:
            print(f"✓ {var} is configured")

    if missing_required:
        print(
            f"✗ Missing required environment variables: {', '.join(missing_required)}"
        )
        return False

    if missing_optional:
        print(
            f"⚠ Missing optional environment variables: {', '.join(missing_optional)}"
        )
        print("  The platform will work with available LLM providers only")

    # Check if .env file exists
    env_file = project_root / ".env"
    if env_file.exists():
        print("✓ .env file found")
    else:
        print("⚠ No .env file found. Consider creating one from .env.example")

    return True


def install_playwright_browsers():
    """Install Playwright browsers if needed"""
    try:
        print("🎭 Installing Playwright browsers...")
        subprocess.run(
            [sys.executable, "-m", "playwright", "install", "chromium"],
            check=True,
            capture_output=True,
        )
        print("✓ Playwright browsers installed")
    except subprocess.CalledProcessError as e:
        print(f"✗ Failed to install Playwright browsers: {e}")
        print("You may need to install manually: playwright install chromium")


def main():
    print("🚀 Starting Intelligent Web Scraping Platform (Development Mode)")
    print("=" * 60)

    # Check environment
    if not check_environment():
        sys.exit(1)

    # Check Redis connection
    try:
        if not asyncio.run(check_redis()):
            print("\n💡 To start Redis locally:")
            print("   - macOS: brew install redis && brew services start redis")
            print(
                "   - Linux: sudo apt-get install redis-server && sudo systemctl start redis"
            )
            print("   - Docker: docker run -d -p 6379:6379 redis:alpine")
            sys.exit(1)
    except KeyboardInterrupt:
        sys.exit(1)

    # Install browsers
    install_playwright_browsers()

    print(f"\n🌐 Starting development server...")
    print(f"   API: http://{settings.api_host}:{settings.api_port}/api")
    print(f"   Dashboard: http://{settings.api_host}:{settings.api_port}/dashboard")
    print(f"   Docs: http://{settings.api_host}:{settings.api_port}/docs")
    print("\n" + "=" * 60)

    # Start the server
    try:
        import uvicorn

        uvicorn.run(
            "scraping_platform.main:app",
            host=settings.api_host,
            port=settings.api_port,
            reload=True,
            log_level="info",
        )
    except KeyboardInterrupt:
        print("\n👋 Shutting down development server")
    except Exception as e:
        print(f"\n💥 Server error: {e}")
        sys.exit(1)


if __name__ == "__main__":
    main()
