#!/bin/bash

# Docker setup script for Intelligent Web Scraping Platform

set -e

echo "🐳 Setting up Docker environment for Intelligent Web Scraping Platform"
echo "=================================================================="

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Functions
print_status() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check if Docker is installed and running
check_docker() {
    print_status "Checking Docker installation..."
    
    if ! command -v docker &> /dev/null; then
        print_error "Docker is not installed. Please install Docker first."
        echo "Visit: https://docs.docker.com/get-docker/"
        exit 1
    fi
    
    if ! docker info &> /dev/null; then
        print_error "Docker is not running. Please start Docker."
        exit 1
    fi
    
    print_success "Docker is installed and running"
}

# Check if Docker Compose is available
check_docker_compose() {
    print_status "Checking Docker Compose..."
    
    if ! command -v docker-compose &> /dev/null && ! docker compose version &> /dev/null; then
        print_error "Docker Compose is not available."
        echo "Please install Docker Compose or use a newer version of Docker with built-in compose."
        exit 1
    fi
    
    print_success "Docker Compose is available"
}

# Create necessary directories
create_directories() {
    print_status "Creating necessary directories..."
    
    mkdir -p config/ssl
    mkdir -p data/postgres
    mkdir -p data/redis
    mkdir -p data/prometheus
    mkdir -p data/grafana
    mkdir -p logs
    
    print_success "Directories created"
}

# Generate SSL certificates (self-signed for development)
generate_ssl() {
    print_status "Generating SSL certificates for development..."
    
    if [ ! -f config/ssl/nginx.crt ]; then
        openssl req -x509 -nodes -days 365 -newkey rsa:2048 \
            -keyout config/ssl/nginx.key \
            -out config/ssl/nginx.crt \
            -subj "/C=US/ST=State/L=City/O=Organization/CN=localhost"
        
        print_success "SSL certificates generated"
    else
        print_warning "SSL certificates already exist"
    fi
}

# Create environment file if it doesn't exist
create_env_file() {
    print_status "Setting up environment file..."
    
    if [ ! -f .env ]; then
        cp .env.example .env
        print_success "Environment file created from template"
        print_warning "Please edit .env file and add your LLM API keys when available"
    else
        print_warning ".env file already exists"
    fi
}

# Build and start services
start_services() {
    print_status "Building and starting services..."
    
    # Use docker-compose or docker compose based on what's available
    if command -v docker-compose &> /dev/null; then
        COMPOSE_CMD="docker-compose"
    else
        COMPOSE_CMD="docker compose"
    fi
    
    # Build the application
    print_status "Building application image..."
    $COMPOSE_CMD build
    
    # Start all services
    print_status "Starting all services..."
    $COMPOSE_CMD up -d
    
    print_success "Services started successfully"
}

# Wait for services to be ready
wait_for_services() {
    print_status "Waiting for services to be ready..."
    
    # Wait for PostgreSQL
    print_status "Waiting for PostgreSQL..."
    sleep 10
    
    # Wait for Redis
    print_status "Waiting for Redis..."
    sleep 5
    
    # Wait for main application
    print_status "Waiting for main application..."
    sleep 15
    
    print_success "Services should be ready"
}

# Display service URLs
show_urls() {
    echo ""
    echo "🚀 Services are now running!"
    echo "=========================="
    echo ""
    echo "📊 Main Application:"
    echo "   • Platform: http://localhost"
    echo "   • API Docs: http://localhost/docs"
    echo "   • Dashboard: http://localhost/dashboard"
    echo "   • Health: http://localhost/health"
    echo ""
    echo "🔧 Management Tools:"
    echo "   • Grafana: http://localhost:3000 (admin/admin)"
    echo "   • Prometheus: http://localhost:9091"
    echo "   • Redis Commander: http://localhost:8081 (admin/admin)"
    echo "   • PgAdmin: http://localhost:8082 (admin@admin.com/admin)"
    echo ""
    echo "🗄️ Direct Access:"
    echo "   • PostgreSQL: localhost:5432 (scraping_user/scraping_pass)"
    echo "   • Redis: localhost:6379"
    echo ""
    echo "📝 Logs:"
    echo "   • View logs: docker-compose logs -f"
    echo "   • App logs: docker-compose logs -f scraping-platform"
    echo ""
    echo "🛑 Stop services:"
    echo "   • Stop: docker-compose down"
    echo "   • Stop + remove volumes: docker-compose down -v"
    echo ""
}

# Health check
health_check() {
    print_status "Performing health check..."
    
    # Check if main application is responding
    if curl -f http://localhost/health &> /dev/null; then
        print_success "Main application is healthy"
    else
        print_warning "Main application is not responding yet (this is normal, it may take a few more seconds)"
    fi
    
    # Check PostgreSQL
    if docker-compose exec -T postgres pg_isready -U scraping_user &> /dev/null; then
        print_success "PostgreSQL is ready"
    else
        print_warning "PostgreSQL is not ready yet"
    fi
    
    # Check Redis
    if docker-compose exec -T redis redis-cli ping &> /dev/null; then
        print_success "Redis is ready"
    else
        print_warning "Redis is not ready yet"
    fi
}

# Main execution
main() {
    check_docker
    check_docker_compose
    create_directories
    generate_ssl
    create_env_file
    start_services
    wait_for_services
    health_check
    show_urls
    
    echo ""
    print_success "Setup complete! 🎉"
    echo ""
    print_warning "Note: LLM providers are not configured yet. The platform will work but"
    print_warning "extraction requests will fail until you add API keys to the .env file."
    echo ""
}

# Handle script interruption
trap 'print_error "Setup interrupted"; exit 1' INT

# Run main function
main "$@"