CREATE TABLE applications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    requester VARCHAR(128) NOT NULL,
    status TEXT NOT NULL DEFAULT 'NEW',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Keep the existing payment queue and expose the same identifiers as the envelope.
ALTER TABLE kafka_outbox
    ADD COLUMN event_id TEXT GENERATED ALWAYS AS (payload->>'eventId') STORED NOT NULL UNIQUE,
    ADD COLUMN event_type TEXT GENERATED ALWAYS AS (payload->>'eventType') STORED NOT NULL,
    ADD COLUMN created_at TIMESTAMPTZ;
UPDATE kafka_outbox SET created_at = (payload->>'occurredAt')::timestamptz;
ALTER TABLE kafka_outbox ALTER COLUMN created_at SET DEFAULT now(),
    ALTER COLUMN created_at SET NOT NULL,
    ADD CHECK (message_key = payload->>'aggregateId');

CREATE VIEW outbox AS
    SELECT id, event_id, event_type, message_key AS aggregate_id, topic,
           payload, created_at, published_at
    FROM kafka_outbox;
