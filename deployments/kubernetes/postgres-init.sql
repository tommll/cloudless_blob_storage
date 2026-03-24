-- PostgreSQL initialization script for routing table

-- Create routing table
CREATE TABLE IF NOT EXISTS bucket_routing (
    logical_name VARCHAR(255) PRIMARY KEY,
    provider VARCHAR(50) NOT NULL,
    region VARCHAR(50) NOT NULL,
    physical_name VARCHAR(255) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    read_only BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Create index on provider for faster lookups
CREATE INDEX IF NOT EXISTS idx_bucket_routing_provider ON bucket_routing(provider);

-- Create index on status
CREATE INDEX IF NOT EXISTS idx_bucket_routing_status ON bucket_routing(status);

-- Insert sample data for testing
INSERT INTO bucket_routing (logical_name, provider, region, physical_name, status)
VALUES
    ('test-bucket-1', 'aws', 'us-east-1', 'physical-test-bucket-1', 'active'),
    ('test-bucket-2', 'azure', 'eastus', 'physical-test-bucket-2', 'active')
ON CONFLICT (logical_name) DO NOTHING;
