ALTER TABLE zones
    ADD COLUMN reentry_policy TEXT NOT NULL DEFAULT 'none',
    ADD COLUMN max_reentries INTEGER NOT NULL DEFAULT 0;

UPDATE zones
SET reentry_policy = CASE WHEN allow_reentry THEN 'unlimited' ELSE 'none' END,
    max_reentries = CASE WHEN allow_reentry THEN 0 ELSE 0 END;

ALTER TABLE zones
    ADD CONSTRAINT zones_reentry_policy_check CHECK (reentry_policy IN ('none', 'limited', 'unlimited')),
    ADD CONSTRAINT zones_max_reentries_check CHECK (max_reentries >= 0);

ALTER TABLE tickets
    ADD COLUMN reentries_used INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN exited_at TIMESTAMPTZ;

ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_status_check;
ALTER TABLE tickets ADD CONSTRAINT tickets_status_check CHECK (status IN ('valid', 'checked_in', 'checked_out', 'revoked'));

ALTER TABLE tickets
    ADD CONSTRAINT tickets_reentries_used_check CHECK (reentries_used >= 0);

ALTER TABLE access_logs DROP CONSTRAINT IF EXISTS access_logs_result_check;
ALTER TABLE access_logs ADD CONSTRAINT access_logs_result_check CHECK (result IN (
    'granted',
    'rejected_expired_qr',
    'rejected_already_used',
    'rejected_wrong_zone',
    'rejected_revoked',
    'rejected_invalid_qr',
    'rejected_capacity_full',
    'rejected_gate_paused',
    'rejected_reentry_not_allowed',
    'rejected_reentry_limit'
));
