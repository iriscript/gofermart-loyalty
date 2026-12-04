CREATE UNIQUE INDEX IF NOT EXISTS withdrawals_order_number_idx
    ON withdrawals (order_number);
