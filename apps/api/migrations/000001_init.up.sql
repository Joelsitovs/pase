CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    full_name TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('organizador', 'operario_puerta', 'asistente')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

CREATE TABLE events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    venue_name TEXT NOT NULL,
    city TEXT NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('draft', 'live', 'finished')),
    total_capacity INTEGER NOT NULL CHECK (total_capacity > 0),
    created_by UUID NOT NULL REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);

CREATE TABLE zones (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    code TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK (capacity > 0),
    color_hex TEXT NOT NULL,
    allow_reentry BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (event_id, code)
);

CREATE TABLE gates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    zone_id UUID NOT NULL REFERENCES zones (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    code TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'paused')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (event_id, code)
);

CREATE TABLE tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    zone_id UUID NOT NULL REFERENCES zones (id),
    holder_name TEXT NOT NULL,
    holder_email TEXT NOT NULL,
    seat_label TEXT,
    totp_secret BYTEA NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('valid', 'checked_in', 'revoked')),
    checked_in_at TIMESTAMPTZ,
    last_gate_id UUID REFERENCES gates (id),
    external_ref TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (event_id, external_ref)
);

CREATE INDEX tickets_event_id_idx ON tickets (event_id);
CREATE INDEX tickets_holder_email_idx ON tickets (holder_email);
CREATE INDEX tickets_zone_id_idx ON tickets (zone_id);

CREATE TABLE access_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    ticket_id UUID REFERENCES tickets (id) ON DELETE SET NULL,
    gate_id UUID NOT NULL REFERENCES gates (id) ON DELETE CASCADE,
    operator_id UUID REFERENCES users (id),
    action TEXT NOT NULL CHECK (action IN ('entry', 'exit')),
    result TEXT NOT NULL CHECK (result IN (
        'granted',
        'rejected_expired_qr',
        'rejected_already_used',
        'rejected_wrong_zone',
        'rejected_revoked',
        'rejected_invalid_qr',
        'rejected_capacity_full'
    )),
    reason TEXT NOT NULL DEFAULT '',
    scanned_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX access_logs_event_id_idx ON access_logs (event_id, scanned_at DESC);
CREATE INDEX access_logs_ticket_id_idx ON access_logs (ticket_id, scanned_at DESC);
