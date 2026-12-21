CREATE TABLE offline_scan_receipts (
    client_scan_id TEXT PRIMARY KEY,
    gate_id UUID NOT NULL REFERENCES gates (id) ON DELETE CASCADE,
    operator_id UUID REFERENCES users (id),
    qr_payload TEXT NOT NULL,
    requested_action TEXT NOT NULL CHECK (requested_action IN ('entry', 'exit')),
    scanned_at TIMESTAMPTZ NOT NULL,
    result TEXT NOT NULL CHECK (result IN (
        'granted',
        'rejected_expired_qr',
        'rejected_already_used',
        'rejected_wrong_zone',
        'rejected_revoked',
        'rejected_invalid_qr',
        'rejected_capacity_full'
    )),
    action TEXT NOT NULL CHECK (action IN ('entry', 'exit')),
    reason TEXT NOT NULL DEFAULT '',
    ticket_id UUID REFERENCES tickets (id) ON DELETE SET NULL,
    access_log_id UUID REFERENCES access_logs (id) ON DELETE SET NULL,
    reconciled_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX offline_scan_receipts_gate_id_idx ON offline_scan_receipts (gate_id, reconciled_at DESC);
