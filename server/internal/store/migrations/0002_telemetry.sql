CREATE TABLE IF NOT EXISTS telemetry (
    id          BIGSERIAL PRIMARY KEY,
    metric      TEXT NOT NULL,
    value       DOUBLE PRECISION NOT NULL,
    context     TEXT NOT NULL DEFAULT '',
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_telemetry_metric ON telemetry(metric, recorded_at);
