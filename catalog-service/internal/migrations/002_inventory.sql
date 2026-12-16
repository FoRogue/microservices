ALTER TABLE products ADD COLUMN stock INTEGER NOT NULL DEFAULT 100 CHECK (stock >= 0);
CREATE TABLE processed_events (
    event_id TEXT PRIMARY KEY,
    aggregate_id UUID NOT NULL,
    event_type TEXT NOT NULL,
    result TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE notifications (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    application_id UUID NOT NULL UNIQUE,
    event_id TEXT NOT NULL UNIQUE REFERENCES processed_events(event_id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
