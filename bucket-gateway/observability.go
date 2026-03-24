package main

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// ObservabilityService handles metrics, logging, and tracing
type ObservabilityService struct {
	requestDuration *prometheus.HistogramVec
	requestCount    *prometheus.CounterVec
	requestSize     *prometheus.HistogramVec
	errorCount      *prometheus.CounterVec
	authFailures    *prometheus.CounterVec
}

func NewObservabilityService(config MetricsConfig) *ObservabilityService {
	return &ObservabilityService{
		requestDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "bucket_gateway_request_duration_seconds",
				Help:    "Request duration in seconds",
				Buckets: prometheus.DefBuckets,
			},
			[]string{"bucket", "operation"},
		),
		requestCount: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "bucket_gateway_requests_total",
				Help: "Total number of requests",
			},
			[]string{"bucket", "operation", "status"},
		),
		requestSize: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "bucket_gateway_request_size_bytes",
				Help:    "Request size in bytes",
				Buckets: prometheus.ExponentialBuckets(1024, 2, 10),
			},
			[]string{"bucket", "operation"},
		),
		errorCount: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "bucket_gateway_errors_total",
				Help: "Total number of errors",
			},
			[]string{"bucket", "operation", "error_type"},
		),
		authFailures: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "bucket_gateway_auth_failures_total",
				Help: "Total number of authentication failures",
			},
			[]string{"bucket", "operation"},
		),
	}
}

// RecordRequest records request metrics
func (o *ObservabilityService) RecordRequest(bucket, key, operation string, duration time.Duration, size int64) {
	o.requestDuration.WithLabelValues(bucket, operation).Observe(duration.Seconds())
	o.requestCount.WithLabelValues(bucket, operation, "success").Inc()
	if size > 0 {
		o.requestSize.WithLabelValues(bucket, operation).Observe(float64(size))
	}

	// Structured logging
	// log.Info("request completed",
	//     "bucket", bucket,
	//     "key", key,
	//     "operation", operation,
	//     "duration_ms", duration.Milliseconds(),
	//     "size_bytes", size,
	// )
}

// RecordError records error metrics
func (o *ObservabilityService) RecordError(bucket, operation string, err error) {
	errorType := "unknown"
	if err != nil {
		errorType = err.Error()
	}
	o.errorCount.WithLabelValues(bucket, operation, errorType).Inc()
}

// RecordAuthFailure records authentication failures
func (o *ObservabilityService) RecordAuthFailure(bucket, operation string) {
	o.authFailures.WithLabelValues(bucket, operation).Inc()
}
