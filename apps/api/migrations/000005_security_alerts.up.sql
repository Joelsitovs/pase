ALTER TABLE gates
    ADD COLUMN is_paused BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN paused_reason TEXT,
    ADD COLUMN paused_at TIMESTAMPTZ;

UPDATE gates
SET is_paused = TRUE,
    paused_at = COALESCE(paused_at, now())
WHERE status = 'paused';

ALTER TABLE access_logs DROP CONSTRAINT IF EXISTS access_logs_result_check;
ALTER TABLE access_logs ADD CONSTRAINT access_logs_result_check CHECK (result IN (
    'granted',
    'rejected_expired_qr',
    'rejected_already_used',
    'rejected_wrong_zone',
    'rejected_revoked',
    'rejected_invalid_qr',
    'rejected_capacity_full',
    'rejected_gate_paused'
));

CREATE TABLE security_alerts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    ticket_id UUID REFERENCES tickets (id) ON DELETE SET NULL,
    gate_id UUID REFERENCES gates (id) ON DELETE SET NULL,
    alert_type TEXT NOT NULL CHECK (alert_type IN (
        'repeated_expired_qr',
        'repeated_duplicate_attempt',
        'gate_rejection_burst'
    )),
    severity TEXT NOT NULL CHECK (severity IN ('medium', 'high')),
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    occurrences INTEGER NOT NULL DEFAULT 1 CHECK (occurrences > 0),
    status TEXT NOT NULL CHECK (status IN ('open', 'resolved')),
    action_taken TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ,
    resolved_by_user_id UUID REFERENCES users (id) ON DELETE SET NULL
);

CREATE INDEX security_alerts_event_status_idx ON security_alerts (event_id, status, updated_at DESC);
CREATE INDEX security_alerts_ticket_id_idx ON security_alerts (ticket_id, status);
CREATE INDEX security_alerts_gate_id_idx ON security_alerts (gate_id, status);

CREATE UNIQUE INDEX security_alerts_open_ticket_type_idx
    ON security_alerts (event_id, ticket_id, alert_type)
    WHERE status = 'open' AND ticket_id IS NOT NULL AND alert_type IN ('repeated_expired_qr', 'repeated_duplicate_attempt');

CREATE UNIQUE INDEX security_alerts_open_gate_burst_idx
    ON security_alerts (event_id, gate_id, alert_type)
    WHERE status = 'open' AND gate_id IS NOT NULL AND alert_type = 'gate_rejection_burst';
