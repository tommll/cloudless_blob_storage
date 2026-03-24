package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

// Client represents a PostgreSQL database client
type Client struct {
	db *sql.DB
}

// Config holds the database connection configuration
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	SSLMode  string
}

// Route represents a bucket routing entry
type Route struct {
	ID           int64
	LogicalName  string
	Provider     string
	PhysicalName string
	Region       string
	ReadOnly     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewClient creates a new database client
func NewClient(cfg Config) (*Client, error) {
	if cfg.SSLMode == "" {
		cfg.SSLMode = "disable"
	}

	connStr := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.Database, cfg.SSLMode,
	)

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}

	// Set connection pool settings
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Verify connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &Client{db: db}, nil
}

// Close closes the database connection
func (c *Client) Close() error {
	if c.db != nil {
		return c.db.Close()
	}
	return nil
}

// Ping verifies the database connection is alive
func (c *Client) Ping(ctx context.Context) error {
	return c.db.PingContext(ctx)
}

// InitSchema initializes the database schema
func (c *Client) InitSchema(ctx context.Context) error {
	schema := `
	CREATE TABLE IF NOT EXISTS routes (
		id SERIAL PRIMARY KEY,
		logical_name VARCHAR(255) UNIQUE NOT NULL,
		provider VARCHAR(50) NOT NULL,
		physical_name VARCHAR(255) NOT NULL,
		region VARCHAR(100),
		read_only BOOLEAN NOT NULL DEFAULT FALSE,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_routes_logical_name ON routes(logical_name);
	CREATE INDEX IF NOT EXISTS idx_routes_provider ON routes(provider);
	`

	_, err := c.db.ExecContext(ctx, schema)
	if err != nil {
		return fmt.Errorf("failed to initialize schema: %w", err)
	}

	// Add read_only column to existing tables if it doesn't exist
	alterSchema := `
	DO $$
	BEGIN
		IF NOT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_name = 'routes' AND column_name = 'read_only'
		) THEN
			ALTER TABLE routes ADD COLUMN read_only BOOLEAN NOT NULL DEFAULT FALSE;
		END IF;
	END $$;
	`

	_, err = c.db.ExecContext(ctx, alterSchema)
	if err != nil {
		return fmt.Errorf("failed to add read_only column: %w", err)
	}

	return nil
}

// UpsertRoute inserts or updates a route entry
func (c *Client) UpsertRoute(ctx context.Context, route Route) error {
	query := `
		INSERT INTO routes (logical_name, provider, physical_name, region, read_only, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (logical_name)
		DO UPDATE SET
			provider = EXCLUDED.provider,
			physical_name = EXCLUDED.physical_name,
			region = EXCLUDED.region,
			read_only = EXCLUDED.read_only,
			updated_at = EXCLUDED.updated_at
	`

	now := time.Now()
	if route.CreatedAt.IsZero() {
		route.CreatedAt = now
	}
	route.UpdatedAt = now

	_, err := c.db.ExecContext(ctx, query,
		route.LogicalName,
		route.Provider,
		route.PhysicalName,
		route.Region,
		route.ReadOnly,
		route.CreatedAt,
		route.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to upsert route: %w", err)
	}

	return nil
}

// GetRoute retrieves a route by logical name
func (c *Client) GetRoute(ctx context.Context, logicalName string) (*Route, error) {
	query := `
		SELECT id, logical_name, provider, physical_name, region, read_only, created_at, updated_at
		FROM routes
		WHERE logical_name = $1
	`

	var route Route
	err := c.db.QueryRowContext(ctx, query, logicalName).Scan(
		&route.ID,
		&route.LogicalName,
		&route.Provider,
		&route.PhysicalName,
		&route.Region,
		&route.ReadOnly,
		&route.CreatedAt,
		&route.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get route: %w", err)
	}

	return &route, nil
}

// DeleteRoute deletes a route by logical name
func (c *Client) DeleteRoute(ctx context.Context, logicalName string) error {
	query := `DELETE FROM routes WHERE logical_name = $1`

	result, err := c.db.ExecContext(ctx, query, logicalName)
	if err != nil {
		return fmt.Errorf("failed to delete route: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("route not found: %s", logicalName)
	}

	return nil
}

// UpdateRouteReadOnly updates the read-only status of a route
func (c *Client) UpdateRouteReadOnly(ctx context.Context, logicalName string, readOnly bool) error {
	query := `
		UPDATE routes
		SET read_only = $1, updated_at = $2
		WHERE logical_name = $3
	`

	now := time.Now()
	result, err := c.db.ExecContext(ctx, query, readOnly, now, logicalName)
	if err != nil {
		return fmt.Errorf("failed to update route read-only status: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("route not found: %s", logicalName)
	}

	return nil
}

// ListRoutes retrieves all routes
func (c *Client) ListRoutes(ctx context.Context) ([]Route, error) {
	query := `
		SELECT id, logical_name, provider, physical_name, region, read_only, created_at, updated_at
		FROM routes
		ORDER BY created_at DESC
	`

	rows, err := c.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list routes: %w", err)
	}
	defer rows.Close()

	var routes []Route
	for rows.Next() {
		var route Route
		err := rows.Scan(
			&route.ID,
			&route.LogicalName,
			&route.Provider,
			&route.PhysicalName,
			&route.Region,
			&route.ReadOnly,
			&route.CreatedAt,
			&route.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan route: %w", err)
		}
		routes = append(routes, route)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating routes: %w", err)
	}

	return routes, nil
}
