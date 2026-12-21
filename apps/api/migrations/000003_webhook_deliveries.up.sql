CREATE TABLE webhook_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL UNIQUE,
    provider_name TEXT NOT NULL,
    payload_sha256 TEXT NOT NULL,
    tickets_synced INTEGER NOT NULL DEFAULT 0 CHECK (tickets_synced >= 0),
    status TEXT NOT NULL CHECK (status IN ('synced', 'rejected')),
    received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX webhook_deliveries_event_id_idx ON webhook_deliveries (event_id, received_at DESC);
