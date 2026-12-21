CREATE TABLE ticket_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    from_user_id UUID REFERENCES users (id) ON DELETE SET NULL,
    from_holder_name TEXT NOT NULL,
    from_holder_email TEXT NOT NULL,
    to_holder_name TEXT NOT NULL,
    to_email TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL CHECK (status IN ('pending', 'accepted', 'cancelled', 'expired')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    accepted_at TIMESTAMPTZ,
    accepted_by_user_id UUID REFERENCES users (id) ON DELETE SET NULL,
    previous_secret_fingerprint TEXT,
    new_secret_fingerprint TEXT
);

CREATE INDEX ticket_transfers_ticket_id_idx ON ticket_transfers (ticket_id, created_at DESC);
CREATE INDEX ticket_transfers_status_idx ON ticket_transfers (status, expires_at);
CREATE UNIQUE INDEX ticket_transfers_one_pending_idx ON ticket_transfers (ticket_id) WHERE status = 'pending';
