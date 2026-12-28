# Makefile for Intelligent Web Scraping Platform

.PHONY: help setup up down logs build clean dev test lint format health

# Default target
help:
	@echo "🕷️  Intelligent Web Scraping Platform"
	@echo "======================================"
	@echo ""
	@echo "Available commands:"
	@echo "  setup     - Setup and start all services"
	@echo "  up        - Start all services"
	@echo "  down      - Stop all services"
	@echo "  restart   - Restart all services"
	@echo "  logs      - View logs from all services"
	@echo "  logs-app  - View logs from main application only"
	@echo "  build     - Build application image"
	@echo "  rebuild   - Rebuild application image (no cache)"
	@echo "  clean     - Clean up containers and volumes"
	@echo "  dev       - Start in development mode with code reloading"
	@echo "  health    - Check health of all services"
	@echo "  shell     - Open shell in main application container"
	@echo "  psql      - Connect to PostgreSQL database"
	@echo "  redis     - Connect to Redis"
	@echo "  test      - Run tests"
	@echo "  lint      - Run linting"
	@echo "  format    - Format code"
	@echo ""

# Setup everything from scratch
setup:
	@echo "🚀 Setting up Intelligent Web Scraping Platform..."
	@docker compose up --build -d

up:
	@echo "▶️  Starting services..."
	@docker compose up -d

down:
	@echo "⏹️  Stopping services..."
	@docker compose down

restart: down up

logs:
	@docker compose logs -f

# View application logs only
logs-app:
	@docker compose logs -f scraping-platform

build:
	@echo "🔨 Building application..."
	@docker compose build

# Rebuild without cache
rebuild:
	@echo "🔨 Rebuilding application (no cache)..."
	@docker compose build --no-cache

# Clean up everything
clean:
	@echo "🧹 Cleaning up..."
	@docker compose down -v --remove-orphans
	@docker system prune -f

# Development mode with live reloading
dev:
	@echo "🛠️  Starting in development mode..."
	@docker compose up --build --watch

# Start locally using uv (development)
start-dev:
	@bash ./development-start.sh

# Start locally using uv (production-like)
start-prod:
	@bash ./production-start.sh

health:
	@echo "🏥 Checking service health..."
	@echo "Main App:"
	@curl -f http://localhost:8000/api/v1/platform/health 2>/dev/null && echo "  ✅ Healthy" || echo "  ❌ Unhealthy"
	@echo "PostgreSQL:"
	@docker compose exec -T postgres pg_isready -U scraping_user 2>/dev/null && echo "  ✅ Ready" || echo "  ❌ Not Ready"
	@echo "Redis:"
	@docker compose exec -T redis redis-cli ping 2>/dev/null && echo "  ✅ Ready" || echo "  ❌ Not Ready"
	@echo "Grafana:"
	@curl -f http://localhost:3000/api/health 2>/dev/null && echo "  ✅ Ready" || echo "  ❌ Not Ready"

# Open shell in main container
shell:
	@docker compose exec scraping-platform /bin/bash

psql:
	@docker compose exec postgres psql -U scraping_user -d scraping_db

redis:
	@docker compose exec redis redis-cli

test:
	@uv run pytest

lint:
	@uvx ruff check app helpers scrapers utils

format:
	@uvx ruff format app helpers scrapers utils

urls:
	@echo "📊 Service URLs:"
	@echo "=================="
	@echo "Main Platform:     http://localhost:8000"
	@echo "API Documentation: http://localhost:8000/docs"
	@echo "Dashboard:         http://localhost:8000/api/v1/dashboard"
	@echo "Health Check:      http://localhost:8000/api/v1/platform/health"
	@echo ""
	@echo "🔧 Management Tools:"
	@echo "Grafana:          http://localhost:3000 (admin/admin)"
	@echo "Prometheus:       http://localhost:9091"
	@echo "Redis Commander:  http://localhost:8081 (admin/admin)"
	@echo "PgAdmin:          http://localhost:8082 (admin@admin.com/admin)"

# Quick status check
status:
	@echo "📊 Service Status:"
	@echo "=================="
	@docker compose ps

backup:
	@echo "💾 Creating database backup..."
	@docker compose exec postgres pg_dump -U scraping_user scraping_db > backup_$(shell date +%Y%m%d_%H%M%S).sql
	@echo "Backup created: backup_$(shell date +%Y%m%d_%H%M%S).sql"

stats:
	@echo "📊 Resource Usage:"
	@echo "=================="
	@docker stats --no-stream --format "table {{.Container}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.NetIO}}"