-- Initialize database for scraping platform
-- This script runs when PostgreSQL container starts

-- Create extensions if they don't exist
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_stat_statements";

-- Create jobs table for persistent job storage
CREATE TABLE IF NOT EXISTS jobs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(255),
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    request_data JSONB NOT NULL,
    results JSONB DEFAULT '[]'::jsonb,
    progress INTEGER DEFAULT 0,
    total_urls INTEGER DEFAULT 0,
    completed_urls INTEGER DEFAULT 0,
    failed_urls INTEGER DEFAULT 0,
    total_cost DECIMAL(10,6) DEFAULT 0,
    total_tokens INTEGER DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    started_at TIMESTAMP WITH TIME ZONE,
    completed_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Create index on status for efficient querying
CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status);
CREATE INDEX IF NOT EXISTS idx_jobs_created_at ON jobs(created_at);

-- Create extraction results table
CREATE TABLE IF NOT EXISTS extraction_results (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    job_id UUID REFERENCES jobs(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    status VARCHAR(50) NOT NULL,
    data JSONB,
    raw_content TEXT,
    metadata JSONB,
    error_message TEXT,
    provider_used VARCHAR(100),
    model_used VARCHAR(100),
    tokens_used INTEGER DEFAULT 0,
    cost_estimate DECIMAL(10,6) DEFAULT 0,
    processing_time DECIMAL(8,3) DEFAULT 0,
    confidence_score DECIMAL(3,2),
    validation_errors JSONB DEFAULT '[]'::jsonb,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    completed_at TIMESTAMP WITH TIME ZONE
);

-- Create indexes for extraction results
CREATE INDEX IF NOT EXISTS idx_extraction_results_job_id ON extraction_results(job_id);
CREATE INDEX IF NOT EXISTS idx_extraction_results_status ON extraction_results(status);
CREATE INDEX IF NOT EXISTS idx_extraction_results_provider ON extraction_results(provider_used);
CREATE INDEX IF NOT EXISTS idx_extraction_results_created_at ON extraction_results(created_at);

-- Create metrics table for analytics
CREATE TABLE IF NOT EXISTS metrics (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    metric_name VARCHAR(100) NOT NULL,
    metric_value DECIMAL(15,6) NOT NULL,
    labels JSONB DEFAULT '{}'::jsonb,
    timestamp TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Create index on metrics
CREATE INDEX IF NOT EXISTS idx_metrics_name_timestamp ON metrics(metric_name, timestamp);
CREATE INDEX IF NOT EXISTS idx_metrics_timestamp ON metrics(timestamp);

-- Create schemas table for schema management
CREATE TABLE IF NOT EXISTS schemas (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(255) NOT NULL UNIQUE,
    description TEXT,
    schema_data JSONB NOT NULL,
    version VARCHAR(50) DEFAULT '1.0',
    is_active BOOLEAN DEFAULT true,
    usage_count INTEGER DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Insert default schemas
INSERT INTO schemas (name, description, schema_data, version) VALUES
(
    'ecommerce_product',
    'Extract product information from e-commerce pages',
    '{
        "name": "ecommerce_product",
        "description": "Extract product information from e-commerce pages",
        "fields": [
            {
                "name": "title",
                "type": "string",
                "description": "Product title or name",
                "required": true
            },
            {
                "name": "price",
                "type": "float",
                "description": "Current product price",
                "required": true,
                "min_value": 0
            },
            {
                "name": "original_price",
                "type": "float",
                "description": "Original price before discount",
                "required": false,
                "min_value": 0
            },
            {
                "name": "description",
                "type": "string",
                "description": "Product description",
                "required": false
            },
            {
                "name": "brand",
                "type": "string",
                "description": "Brand name",
                "required": false
            },
            {
                "name": "availability",
                "type": "string",
                "description": "Stock availability status",
                "required": false,
                "allowed_values": ["in_stock", "out_of_stock", "limited", "pre_order"]
            },
            {
                "name": "rating",
                "type": "float",
                "description": "Average customer rating",
                "required": false,
                "min_value": 0,
                "max_value": 5
            },
            {
                "name": "review_count",
                "type": "integer",
                "description": "Number of customer reviews",
                "required": false,
                "min_value": 0
            },
            {
                "name": "images",
                "type": "array",
                "description": "Product image URLs",
                "required": false,
                "array_item_type": "url"
            }
        ]
    }',
    '1.0'
) ON CONFLICT (name) DO NOTHING;

INSERT INTO schemas (name, description, schema_data, version) VALUES
(
    'news_article',
    'Extract article information from news websites',
    '{
        "name": "news_article",
        "description": "Extract article information from news websites",
        "fields": [
            {
                "name": "headline",
                "type": "string",
                "description": "Article headline or title",
                "required": true
            },
            {
                "name": "author",
                "type": "string",
                "description": "Article author name",
                "required": false
            },
            {
                "name": "publish_date",
                "type": "date",
                "description": "Article publication date",
                "required": false
            },
            {
                "name": "content",
                "type": "string",
                "description": "Full article content/body",
                "required": true
            },
            {
                "name": "summary",
                "type": "string",
                "description": "Article summary or excerpt",
                "required": false,
                "max_length": 500
            },
            {
                "name": "category",
                "type": "string",
                "description": "Article category or section",
                "required": false
            },
            {
                "name": "tags",
                "type": "array",
                "description": "Article tags or keywords",
                "required": false,
                "array_item_type": "string"
            }
        ]
    }',
    '1.0'
) ON CONFLICT (name) DO NOTHING;

-- Create function to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

-- Create triggers for updated_at
DROP TRIGGER IF EXISTS update_jobs_updated_at ON jobs;
CREATE TRIGGER update_jobs_updated_at
    BEFORE UPDATE ON jobs
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS update_schemas_updated_at ON schemas;
CREATE TRIGGER update_schemas_updated_at
    BEFORE UPDATE ON schemas
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Create views for common queries
CREATE OR REPLACE VIEW job_summary AS
SELECT 
    id,
    name,
    status,
    progress,
    total_urls,
    completed_urls,
    failed_urls,
    total_cost,
    total_tokens,
    created_at,
    completed_at,
    EXTRACT(EPOCH FROM (COALESCE(completed_at, NOW()) - created_at)) as duration_seconds
FROM jobs;

CREATE OR REPLACE VIEW provider_stats AS
SELECT 
    provider_used,
    COUNT(*) as total_requests,
    COUNT(*) FILTER (WHERE status = 'completed') as successful_requests,
    COUNT(*) FILTER (WHERE status = 'failed') as failed_requests,
    AVG(processing_time) as avg_processing_time,
    SUM(tokens_used) as total_tokens,
    SUM(cost_estimate) as total_cost
FROM extraction_results
WHERE provider_used IS NOT NULL
GROUP BY provider_used;