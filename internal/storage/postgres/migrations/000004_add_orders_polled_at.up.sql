ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS polled_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS orders_pending_poll_idx
    ON orders (polled_at ASC NULLS FIRST, uploaded_at)
    WHERE status IN ('NEW', 'PROCESSING');
