package store

import (
	"context"
	"time"
)

// TelemetryPoint is one recorded measurement.
type TelemetryPoint struct {
	Metric     string
	Value      float64
	Context    string
	RecordedAt time.Time
}

// RecordTelemetry stores one measurement for long-term tracking.
func (s *Store) RecordTelemetry(ctx context.Context, metric string, value float64, context_ string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO telemetry (metric, value, context) VALUES ($1, $2, $3)`,
		metric, value, context_)
	return err
}

// LoadTelemetry returns every recorded point for a metric, oldest first.
func (s *Store) LoadTelemetry(ctx context.Context, metric string) ([]TelemetryPoint, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT metric, value, context, recorded_at FROM telemetry
		 WHERE metric=$1 ORDER BY recorded_at, id`, metric)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TelemetryPoint
	for rows.Next() {
		var p TelemetryPoint
		if err := rows.Scan(&p.Metric, &p.Value, &p.Context, &p.RecordedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
