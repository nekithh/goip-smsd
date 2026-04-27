CREATE TABLE IF NOT EXISTS outbound_sms (
    id           BIGSERIAL      PRIMARY KEY,
    session_id   INTEGER        NOT NULL,
    dest         TEXT           NOT NULL,
    body         TEXT           NOT NULL,
    success      BOOLEAN        NOT NULL DEFAULT true,
    error_text   TEXT,
    send_id      TEXT,
    tel_id       TEXT,
    sms_no       TEXT,
    raw_transcript TEXT, -- joined device lines (newline-separated)
    created_at   TIMESTAMPTZ    NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_outbound_sms_created_at ON outbound_sms (created_at DESC);
