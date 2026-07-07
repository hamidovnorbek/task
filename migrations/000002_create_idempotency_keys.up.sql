-- Supports idempotent driver creation: a client may send an Idempotency-Key
-- header on POST /drivers so that retries after a network failure do not create
-- duplicate drivers.
--
-- The key is inserted first inside the create transaction; its PRIMARY KEY
-- serialises concurrent retries (the second inserter blocks, then replays once
-- the first commits). request_fingerprint lets us reject the same key reused
-- for a different payload. No FK to drivers(id): the key row is written before
-- the driver row within the same transaction.
CREATE TABLE idempotency_keys (
    key                 TEXT        PRIMARY KEY,
    driver_id           UUID        NOT NULL,
    request_fingerprint TEXT        NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
