from typing import Dict, Any, List
from datetime import datetime, timedelta
import asyncio
from collections import defaultdict, deque
import structlog
from prometheus_client import Counter, Histogram, Gauge, start_http_server

from ..config import settings
from ..models.extraction import ExtractionResult, ExtractionStats

logger = structlog.get_logger()


class MetricsCollector:
    """Collect and track platform metrics"""
    
    def __init__(self):
        self.stats = ExtractionStats()
        
        # Time-series data for analytics (keep last 24 hours)
        self.request_history = deque(maxlen=1440)  # 24 hours * 60 minutes
        self.cost_history = deque(maxlen=1440)
        self.response_time_history = deque(maxlen=1440)
        
        # Provider performance tracking
        self.provider_performance = defaultdict(lambda: {
            'response_times': deque(maxlen=100),
            'success_rate': deque(maxlen=100),
            'hourly_requests': deque(maxlen=24)
        })
        
        # Prometheus metrics
        self._setup_prometheus_metrics()
        
        # Start background tasks
        self._metrics_task = None
        if settings.enable_prometheus:
            self._start_metrics_collection()
    
    def _setup_prometheus_metrics(self):
        """Set up Prometheus metrics"""
        self.prom_requests_total = Counter(
            'scraping_requests_total',
            'Total number of scraping requests',
            ['provider', 'status']
        )
        
        self.prom_response_time = Histogram(
            'scraping_response_time_seconds',
            'Response time for scraping requests',
            ['provider']
        )
        
        self.prom_tokens_used = Counter(
            'scraping_tokens_total',
            'Total tokens used',
            ['provider']
        )
        
        self.prom_cost = Counter(
            'scraping_cost_total',
            'Total cost incurred',
            ['provider']
        )
        
        self.prom_active_jobs = Gauge(
            'scraping_active_jobs',
            'Number of active scraping jobs'
        )
        
        self.prom_queue_size = Gauge(
            'scraping_queue_size',
            'Size of the job queue',
            ['queue_type']
        )
        
        self.prom_compression_ratio = Histogram(
            'scraping_compression_ratio',
            'Token compression ratio achieved'
        )
        
        self.prom_cache_hits = Counter(
            'scraping_cache_hits_total',
            'Number of cache hits'
        )
        
        self.prom_cache_misses = Counter(
            'scraping_cache_misses_total',
            'Number of cache misses'
        )
    
    def _start_metrics_collection(self):
        """Start Prometheus metrics server"""
        try:
            start_http_server(settings.prometheus_port)
            logger.info("Prometheus metrics server started", port=settings.prometheus_port)
            
            # Start background metrics collection
            self._metrics_task = asyncio.create_task(self._collect_metrics_loop())
            
        except Exception as e:
            logger.error("Failed to start Prometheus server", error=str(e))
    
    async def _collect_metrics_loop(self):
        """Background task to collect periodic metrics"""
        while True:
            try:
                await asyncio.sleep(60)  # Collect every minute
                await self._collect_periodic_metrics()
                
            except asyncio.CancelledError:
                break
            except Exception as e:
                logger.error("Metrics collection error", error=str(e))
                await asyncio.sleep(60)
    
    async def _collect_periodic_metrics(self):
        """Collect metrics that need periodic updates"""
        current_time = datetime.utcnow()
        
        # Record hourly request counts
        hour_key = current_time.replace(minute=0, second=0, microsecond=0)
        
        # Add current metrics to history
        self.request_history.append({
            'timestamp': current_time,
            'total_requests': self.stats.total_requests,
            'successful': self.stats.successful_extractions,
            'failed': self.stats.failed_extractions
        })
        
        self.cost_history.append({
            'timestamp': current_time,
            'total_cost': self.stats.total_cost,
            'compression_savings': self.stats.compression_savings,
            'caching_savings': self.stats.caching_savings
        })
        
        self.response_time_history.append({
            'timestamp': current_time,
            'avg_response_time': self.stats.average_processing_time
        })
    
    def record_extraction(self, result: ExtractionResult):
        """Record metrics for a completed extraction"""
        # Update global stats
        self.stats.add_result(result)
        
        # Update Prometheus metrics
        status = 'success' if result.success else 'failure'
        provider = result.provider_used or 'unknown'
        
        self.prom_requests_total.labels(provider=provider, status=status).inc()
        
        if result.processing_time > 0:
            self.prom_response_time.labels(provider=provider).observe(result.processing_time)
        
        if result.tokens_used > 0:
            self.prom_tokens_used.labels(provider=provider).inc(result.tokens_used)
        
        if result.cost_estimate > 0:
            self.prom_cost.labels(provider=provider).inc(result.cost_estimate)
        
        # Update provider performance tracking
        if provider != 'unknown':
            perf = self.provider_performance[provider]
            perf['response_times'].append(result.processing_time)
            perf['success_rate'].append(1.0 if result.success else 0.0)
        
        logger.debug("Extraction metrics recorded", 
                    provider=provider, 
                    status=status,
                    tokens=result.tokens_used,
                    cost=result.cost_estimate)
    
    def record_compression(self, original_tokens: int, compressed_tokens: int, savings: float):
        """Record token compression metrics"""
        if original_tokens > 0:
            ratio = compressed_tokens / original_tokens
            self.prom_compression_ratio.observe(ratio)
            self.stats.compression_savings += savings
    
    def record_cache_hit(self):
        """Record cache hit"""
        self.prom_cache_hits.inc()
    
    def record_cache_miss(self):
        """Record cache miss"""
        self.prom_cache_misses.inc()
    
    def record_queue_size(self, queue_type: str, size: int):
        """Record job queue size"""
        self.prom_queue_size.labels(queue_type=queue_type).set(size)
    
    def record_active_jobs(self, count: int):
        """Record number of active jobs"""
        self.prom_active_jobs.set(count)
    
    def get_stats(self) -> ExtractionStats:
        """Get current statistics"""
        return self.stats
    
    def get_hourly_stats(self, hours: int = 24) -> Dict[str, Any]:
        """Get statistics for the last N hours"""
        cutoff_time = datetime.utcnow() - timedelta(hours=hours)
        
        # Filter recent history
        recent_requests = [
            entry for entry in self.request_history 
            if entry['timestamp'] > cutoff_time
        ]
        
        recent_costs = [
            entry for entry in self.cost_history
            if entry['timestamp'] > cutoff_time
        ]
        
        recent_response_times = [
            entry for entry in self.response_time_history
            if entry['timestamp'] > cutoff_time
        ]
        
        return {
            'timerange': f'last_{hours}_hours',
            'request_trends': recent_requests,
            'cost_trends': recent_costs,
            'performance_trends': recent_response_times,
            'provider_performance': self._get_provider_performance_summary()
        }
    
    def _get_provider_performance_summary(self) -> Dict[str, Any]:
        """Get summary of provider performance"""
        summary = {}
        
        for provider, perf_data in self.provider_performance.items():
            response_times = list(perf_data['response_times'])
            success_rates = list(perf_data['success_rate'])
            
            summary[provider] = {
                'avg_response_time': sum(response_times) / len(response_times) if response_times else 0,
                'success_rate': sum(success_rates) / len(success_rates) if success_rates else 0,
                'total_requests': len(response_times),
                'recent_performance': {
                    'last_10_avg_time': sum(response_times[-10:]) / min(10, len(response_times)) if response_times else 0,
                    'last_10_success_rate': sum(success_rates[-10:]) / min(10, len(success_rates)) if success_rates else 0
                }
            }
        
        return summary
    
    def get_cost_breakdown(self) -> Dict[str, Any]:
        """Get detailed cost breakdown"""
        return {
            'total_cost': self.stats.total_cost,
            'provider_costs': {
                provider: stats.get('total_cost', 0)
                for provider, stats in self.stats.provider_stats.items()
            },
            'savings': {
                'compression_savings': self.stats.compression_savings,
                'caching_savings': self.stats.caching_savings,
                'total_savings': self.stats.compression_savings + self.stats.caching_savings
            },
            'cost_per_request': self.stats.total_cost / max(self.stats.total_requests, 1),
            'cost_per_token': self.stats.total_cost / max(self.stats.total_tokens, 1)
        }
    
    def get_performance_report(self) -> Dict[str, Any]:
        """Generate comprehensive performance report"""
        return {
            'summary': {
                'total_requests': self.stats.total_requests,
                'success_rate': self.stats.successful_extractions / max(self.stats.total_requests, 1),
                'avg_processing_time': self.stats.average_processing_time,
                'total_cost': self.stats.total_cost,
                'total_tokens': self.stats.total_tokens
            },
            'providers': self.stats.provider_stats,
            'cost_optimization': {
                'compression_enabled': settings.enable_token_compression,
                'caching_enabled': settings.enable_caching,
                'compression_savings': self.stats.compression_savings,
                'caching_savings': self.stats.caching_savings,
                'total_savings': self.stats.compression_savings + self.stats.caching_savings
            },
            'recent_trends': self.get_hourly_stats(24)
        }
    
    def export_metrics(self, format: str = 'json') -> str:
        """Export metrics in specified format"""
        if format.lower() == 'json':
            import json
            return json.dumps(self.get_performance_report(), indent=2, default=str)
        elif format.lower() == 'csv':
            return self._export_csv()
        else:
            raise ValueError(f"Unsupported export format: {format}")
    
    def _export_csv(self) -> str:
        """Export metrics as CSV"""
        import csv
        import io
        
        output = io.StringIO()
        writer = csv.writer(output)
        
        # Write headers
        writer.writerow([
            'timestamp', 'provider', 'status', 'processing_time', 
            'tokens_used', 'cost_estimate', 'confidence_score'
        ])
        
        # Note: This would need to be extended to actually track individual requests
        # For now, return summary data
        report = self.get_performance_report()
        
        for provider, stats in report['providers'].items():
            writer.writerow([
                datetime.utcnow().isoformat(),
                provider,
                'summary',
                stats.get('avg_time', 0),
                stats.get('total_tokens', 0),
                stats.get('total_cost', 0),
                'N/A'
            ])
        
        return output.getvalue()
    
    async def cleanup(self):
        """Clean up metrics collector"""
        if self._metrics_task:
            self._metrics_task.cancel()
            try:
                await self._metrics_task
            except asyncio.CancelledError:
                pass
        
        logger.info("Metrics collector cleaned up")