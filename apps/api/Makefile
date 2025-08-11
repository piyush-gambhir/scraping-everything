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
	@./scripts/docker-setup.sh

# Start services
up:
	@echo "▶️  Starting services..."
	@docker-compose up -d

# Stop services
down:
	@echo "⏹️  Stopping services..."
	@docker-compose down

# Restart services
restart: down up

# View logs
logs:
	@docker-compose logs -f

# View application logs only
logs-app:
	@docker-compose logs -f scraping-platform

# Build application
build:
	@echo "🔨 Building application..."
	@docker-compose build

# Rebuild without cache
rebuild:
	@echo "🔨 Rebuilding application (no cache)..."
	@docker-compose build --no-cache

# Clean up everything
clean:
	@echo "🧹 Cleaning up..."
	@docker-compose down -v --remove-orphans
	@docker system prune -f

# Development mode with live reloading
dev:
	@echo "🛠️  Starting in development mode..."
	@docker-compose -f docker-compose.yml -f docker-compose.override.yml up

# Start locally using uv (development)
start-dev:
	@bash ./development-start.sh

# Start locally using uv (production-like)
start-prod:
	@bash ./production-start.sh

# Health check
health:
	@echo "🏥 Checking service health..."
	@echo "Main App:"
	@curl -f http://localhost:8000/api/v1/platform/health 2>/dev/null && echo "  ✅ Healthy" || echo "  ❌ Unhealthy"
	@echo "PostgreSQL:"
	@docker-compose exec -T postgres pg_isready -U scraping_user 2>/dev/null && echo "  ✅ Ready" || echo "  ❌ Not Ready"
	@echo "Redis:"
	@docker-compose exec -T redis redis-cli ping 2>/dev/null && echo "  ✅ Ready" || echo "  ❌ Not Ready"
	@echo "Grafana:"
	@curl -f http://localhost:3000/api/health 2>/dev/null && echo "  ✅ Ready" || echo "  ❌ Not Ready"

# Open shell in main container
shell:
	@docker-compose exec scraping-platform /bin/bash

# Connect to PostgreSQL
psql:
	@docker-compose exec postgres psql -U scraping_user -d scraping_db

# Connect to Redis
redis:
	@docker-compose exec redis redis-cli

# Run tests
test:
	@docker-compose exec scraping-platform uv run pytest

# Run linting
lint:
	@docker-compose exec scraping-platform uv run ruff check src/

# Format code
format:
	@docker-compose exec scraping-platform uv run ruff format src/

# Show service URLs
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
	@docker-compose ps

# Backup database
backup:
	@echo "💾 Creating database backup..."
	@docker-compose exec postgres pg_dump -U scraping_user scraping_db > backup_$(shell date +%Y%m%d_%H%M%S).sql
	@echo "Backup created: backup_$(shell date +%Y%m%d_%H%M%S).sql"

# Show resource usage
stats:
	@echo "📊 Resource Usage:"
	@echo "=================="
	@docker stats --no-stream --format "table {{.Container}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.NetIO}}"