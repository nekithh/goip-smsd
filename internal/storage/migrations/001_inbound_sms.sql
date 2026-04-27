CREATE TABLE IF NOT EXISTS inbound_sms (
    recvid         TEXT        PRIMARY KEY,
    client_id      TEXT,
    gsm_channel_id INTEGER,
    srcnum         TEXT,
    msg            TEXT,
    received_at    TIMESTAMPTZ NOT NULL,
    raw            TEXT
);

CREATE INDEX IF NOT EXISTS idx_inbound_sms_received_at ON inbound_sms (received_at DESC);
CREATE INDEX IF NOT EXISTS idx_inbound_sms_client_id   ON inbound_sms (client_id);
