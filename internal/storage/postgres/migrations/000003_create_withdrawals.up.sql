CREATE TABLE IF NOT EXISTS withdrawals (
    id           BIGSERIAL      PRIMARY KEY,
    order_number TEXT           NOT NULL,
    user_id      BIGINT         NOT NULL REFERENCES users (id),
    sum          NUMERIC(12, 2) NOT NULL CHECK (sum > 0),
    processed_at TIMESTAMPTZ    NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS withdrawals_user_id_processed_at_idx
    ON withdrawals (user_id, processed_at DESC);
