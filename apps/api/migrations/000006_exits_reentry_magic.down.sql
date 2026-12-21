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

ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_reentries_used_check;
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_status_check;
ALTER TABLE tickets ADD CONSTRAINT tickets_status_check CHECK (status IN ('valid', 'checked_in', 'revoked'));

ALTER TABLE tickets
    DROP COLUMN IF EXISTS exited_at,
    DROP COLUMN IF EXISTS reentries_used;

ALTER TABLE zones DROP CONSTRAINT IF EXISTS zones_max_reentries_check;
ALTER TABLE zones DROP CONSTRAINT IF EXISTS zones_reentry_policy_check;
ALTER TABLE zones
    DROP COLUMN IF EXISTS max_reentries,
    DROP COLUMN IF EXISTS reentry_policy;
