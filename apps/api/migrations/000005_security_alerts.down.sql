DROP TABLE IF EXISTS security_alerts;

ALTER TABLE access_logs DROP CONSTRAINT IF EXISTS access_logs_result_check;
ALTER TABLE access_logs ADD CONSTRAINT access_logs_result_check CHECK (result IN (
    'granted',
    'rejected_expired_qr',
    'rejected_already_used',
    'rejected_wrong_zone',
    'rejected_revoked',
    'rejected_invalid_qr',
    'rejected_capacity_full'
));

ALTER TABLE gates
    DROP COLUMN IF EXISTS paused_at,
    DROP COLUMN IF EXISTS paused_reason,
    DROP COLUMN IF EXISTS is_paused;
